package itest

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"pyroscope-java-itest/dockertest"
	"pyroscope-java-itest/require"
)

// The last release whose v2 compaction keeps one profile per (series,
// timestamp) and drops the others. 2.5.0 stopped doing that, so with a newer
// image this test could not see the loss; the control in compact guards
// against such an update.
const deduplicatingPyroscopeImage = "grafana/pyroscope:2.4.5@sha256:eddd9a0150428110d06e2dc3bd72aceba0704945326f5d1540dbf8c139706ede"

const (
	timestampsUploadInterval = 5 * time.Second
	// Uploads to check per instance.
	timestampsUploads = 3
	// Level 0 blocks are compacted in batches of this size.
	compactionBatch = 20
)

// Two instances with identical series labels start profiling within the same
// second. If the agent truncates timestamps to seconds, their profiles have
// equal timestamps, and compaction drops the profiles of one instance.
func TestProfileTimestamps(t *testing.T) {
	// Like TestBootstrapClassloader, this does not depend on the matrix axes.
	if envDockerfile() != "ubuntu-test.Dockerfile" || envImageVersion() != "22.04" || envJavaVersion() != "17" {
		t.Skipf("skipping timestamps check for non-default matrix combo %s %s java %s",
			envDockerfile(), envImageVersion(), envJavaVersion())
	}

	const service = "profile-timestamps"
	network := dockertest.CreateNetwork(t)
	// Blocks with the server's own profiles can share the shard of this test, and
	// their age can then cut a compaction batch short, even between the control profiles.
	server := startPyroscopeImage(t, network, deduplicatingPyroscopeImage, "-self-profiling.disable-push=true")
	image := buildAppImage(t, envDockerfile(), envImageVersion(), envJavaVersion())

	const startAtFile = "/tmp/start-at"
	run := func(workload string) (*uploadRecorder, *dockertest.Container) {
		recorder := startUploadRecorder(t, server)
		c := dockertest.StartContainer(t, dockertest.ContainerRequest{
			Image:      image,
			ExtraHosts: []string{"host.docker.internal:host-gateway"},
			Env: map[string]string{
				"PYROSCOPE_SERVER_ADDRESS":   recorder.url,
				"PYROSCOPE_APPLICATION_NAME": service,
				"PYROSCOPE_UPLOAD_INTERVAL":  timestampsUploadInterval.String(),
			},
			Cmd: []string{"java", "-cp", "/app/agent/build/libs/pyroscope.jar",
				"demo/src/main/java/ProfileTimestampsApp.java", workload, startAtFile},
			WaitFor: dockertest.WaitForLog("ready", time.Minute),
		})
		return recorder, c
	}
	recorderA, containerA := run("a")
	recorderB, containerB := run("b")

	second := time.Now().Truncate(time.Second).Add(5 * time.Second)
	startAt := func(c *dockertest.Container, at time.Time) {
		c.Exec(t, []string{"sh", "-c", fmt.Sprintf("echo %d > %s.tmp && mv %s.tmp %s",
			at.UnixMilli(), startAtFile, startAtFile, startAtFile)})
	}
	startAt(containerA, second.Add(100*time.Millisecond))
	startAt(containerB, second.Add(300*time.Millisecond))
	startedA, startedB := waitForStart(t, containerA), waitForStart(t, containerB)
	uploadsA, uploadsB := recorderA.wait(t), recorderB.wait(t)
	// The start of the first profile, not the return of the agent's start, has
	// to be in that second.
	for _, u := range []upload{uploadsA[0], uploadsB[0]} {
		if !u.from.Truncate(time.Second).Equal(second) {
			t.Fatalf("profiling started at %s, want both instances to start within the second %s", u.from, second.UTC())
		}
	}

	// Keep going after a failed check: with affected agents this shows both
	// the equal timestamps and the resulting loss.
	checkUploads(t, "a", uploadsA, startedA)
	checkUploads(t, "b", uploadsB, startedB)
	seen := make(map[time.Time]bool)
	for _, u := range uploadsA {
		seen[u.from] = true
	}
	for _, u := range uploadsB {
		if seen[u.from] {
			t.Errorf("both instances uploaded a profile with timestamp %s", u.from)
		}
	}

	markers := []string{"ProfileTimestampsApp.workloadA", "ProfileTimestampsApp.workloadB"}
	before := queryMarkers(t, server, service, markers...)
	compact(t, server, service)
	after := queryMarkers(t, server, service, markers...)
	for i, marker := range markers {
		t.Logf("%s: %s before compaction, %s after", marker, time.Duration(before[i]), time.Duration(after[i]))
		if before[i] == 0 {
			t.Errorf("%s: no samples", marker)
		}
		if after[i] != before[i] {
			t.Errorf("%s: compaction dropped %s of %s", marker, time.Duration(before[i]-after[i]), time.Duration(before[i]))
		}
	}
}

func checkUploads(t *testing.T, name string, uploads []upload, started appStart) {
	t.Helper()
	const slack = time.Second
	if from := uploads[0].from; from.Before(started.before) || from.After(started.after) {
		t.Errorf("instance %s: first profile starts at %s, but profiling started between %s and %s",
			name, from, started.before, started.after)
	}
	for i, u := range uploads {
		t.Logf("instance %s: %s + %s", name, u.from.Format(time.RFC3339Nano), u.until.Sub(u.from))
		if d := u.until.Sub(u.from); d > timestampsUploadInterval+slack || i > 0 && d < timestampsUploadInterval-slack {
			t.Errorf("instance %s: profile %d covers %s, interval is %s", name, i, d, timestampsUploadInterval)
		}
		if i > 0 && !u.from.Equal(uploads[i-1].until) {
			t.Errorf("instance %s: profile %d does not start where the previous one ends", name, i)
		}
	}
}

// appStart is when profiling started: between before and after.
type appStart struct{ before, after time.Time }

var collectingLine = regexp.MustCompile(`(?m)^collecting (\S+) (\S+)$`)

func waitForStart(t *testing.T, c *dockertest.Container) appStart {
	t.Helper()
	var match []string
	require.Eventually(t, func() bool {
		match = collectingLine.FindStringSubmatch(c.Logs(t))
		return match != nil
	}, time.Minute, time.Second, "profiling did not start")
	var times [2]time.Time
	for i := range times {
		var err error
		times[i], err = time.Parse(time.RFC3339Nano, match[i+1])
		require.NoError(t, err)
	}
	return appStart{before: times[0], after: times[1]}
}

type upload struct{ from, until time.Time }

// uploadRecorder forwards the first timestampsUploads uploads to the server and
// records their time range. It ignores later ones, so the app can keep running.
type uploadRecorder struct {
	url      string
	mu       sync.Mutex
	accepted int
	uploads  []upload
	err      error
}

func startUploadRecorder(t *testing.T, server string) *uploadRecorder {
	t.Helper()
	target, err := url.Parse(server)
	require.NoError(t, err)
	r := &uploadRecorder{}
	proxy := httputil.NewSingleHostReverseProxy(target)
	proxy.ModifyResponse = func(resp *http.Response) error {
		query := resp.Request.URL.Query()
		from, err := parseTimestamp(query.Get("from"))
		until, err2 := parseTimestamp(query.Get("until"))
		if err == nil {
			err = err2
		}
		if resp.StatusCode != http.StatusOK {
			err = fmt.Errorf("upload rejected: HTTP %d", resp.StatusCode)
		}
		r.mu.Lock()
		defer r.mu.Unlock()
		if err != nil {
			r.err = err
		} else {
			r.uploads = append(r.uploads, upload{from: from, until: until})
		}
		return nil
	}

	// Containers have to reach it.
	listener, err := net.Listen("tcp", "0.0.0.0:0")
	require.NoError(t, err)
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		r.mu.Lock()
		r.accepted++
		accept := r.accepted <= timestampsUploads
		r.mu.Unlock()
		if accept {
			proxy.ServeHTTP(w, req)
		}
	})}
	go func() { _ = srv.Serve(listener) }()
	t.Cleanup(func() { _ = srv.Close() })
	r.url = fmt.Sprintf("http://host.docker.internal:%d", listener.Addr().(*net.TCPAddr).Port)
	return r
}

// wait returns the uploads in time order once all are stored.
func (r *uploadRecorder) wait(t *testing.T) []upload {
	t.Helper()
	require.Eventually(t, func() bool {
		r.mu.Lock()
		defer r.mu.Unlock()
		return r.err != nil || len(r.uploads) == timestampsUploads
	}, time.Minute, 100*time.Millisecond, "not enough uploads")
	r.mu.Lock()
	defer r.mu.Unlock()
	require.NoError(t, r.err)
	sort.SliceStable(r.uploads, func(i, j int) bool { return r.uploads[i].from.Before(r.uploads[j].from) })
	return r.uploads
}

// parseTimestamp tells the unit by the number of digits, like the server.
func parseTimestamp(s string) (time.Time, error) {
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return time.Time{}, err
	}
	switch len(s) {
	case 10:
		return time.Unix(n, 0).UTC(), nil
	case 13:
		return time.UnixMilli(n).UTC(), nil
	case 19:
		return time.Unix(0, n).UTC(), nil
	default:
		return time.Time{}, fmt.Errorf("unexpected timestamp %q", s)
	}
}

// compact returns once the blocks written so far are compacted.
func compact(t *testing.T, server, service string) {
	t.Helper()
	const first, second = "compaction_control_first", "compaction_control_second"
	// Control: two different profiles of one series with equal timestamps. The
	// server accepts both, and compaction has to drop one of them.
	timestamp := time.Now()
	pushControl(t, server, service, first, timestamp)
	pushControl(t, server, service, second, timestamp)
	remaining := func() int {
		n := 0
		for _, value := range queryMarkers(t, server, service, first, second) {
			if value > 0 {
				n++
			}
		}
		return n
	}
	if n := remaining(); n != 2 {
		t.Fatalf("control before compaction: got %d profiles, want 2", n)
	}
	// Sequential pushes land in separate level 0 blocks of the same shard, and
	// blocks are batched in order. This completes the batch with the control.
	for i := 1; i <= compactionBatch; i++ {
		pushControl(t, server, service, "compaction_filler", timestamp.Add(time.Duration(i)))
	}
	require.Eventually(t, func() bool { return remaining() == 1 }, time.Minute, time.Second,
		"compaction kept both control profiles: this test needs a server that drops duplicates, %s does not", deduplicatingPyroscopeImage)
}

func pushControl(t *testing.T, server, service, function string, timestamp time.Time) {
	t.Helper()
	query := url.Values{
		"name":       {service + `{role=control}`},
		"from":       {strconv.FormatInt(timestamp.UnixNano(), 10)},
		"until":      {strconv.FormatInt(timestamp.Add(time.Second).UnixNano(), 10)},
		"format":     {"folded"},
		"sampleRate": {"100"},
		"spyName":    {"itest"},
	}
	resp, err := http.Post(server+"/ingest?"+query.Encode(), "text/plain", strings.NewReader(function+" 1\n"))
	require.NoError(t, err)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("push control profile: HTTP %d: %s", resp.StatusCode, body)
	}
}

// queryMarkers returns the CPU time of the stacks with each of the functions.
func queryMarkers(t *testing.T, server, service string, functions ...string) []int64 {
	t.Helper()
	collapsed, err := queryProfile(t, server, cpuNanosecondsProfileType, fmt.Sprintf(`{service_name=%q}`, service))
	require.NoError(t, err)
	totals := make([]int64, len(functions))
	for _, line := range strings.Split(strings.TrimSpace(collapsed), "\n") {
		for i, function := range functions {
			if !strings.Contains(line, function) {
				continue
			}
			value, err := strconv.ParseInt(line[strings.LastIndexByte(line, ' ')+1:], 10, 64)
			require.NoError(t, err)
			totals[i] += value
		}
	}
	return totals
}
