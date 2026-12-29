import io.pyroscope.javaagent.PyroscopeAgent;
import io.pyroscope.javaagent.config.Config;

import java.time.Instant;

/**
 * Used by itest/timestamps_test.go: starts profiling at a given time, runs one of two workloads and exits.
 */
public class ProfileTimestampsApp {
    private static volatile long sink;

    public static void main(String[] args) throws InterruptedException {
        String workload = args[0];
        Instant startAt = Instant.ofEpochMilli(Long.parseLong(args[1]));
        long runForMillis = Long.parseLong(args[2]);

        Thread worker = new Thread(workload.equals("a")
            ? ProfileTimestampsApp::workloadA
            : ProfileTimestampsApp::workloadB);
        worker.setDaemon(true);
        worker.start();
        PyroscopeAgent.Options options = new PyroscopeAgent.Options.Builder(Config.build()).build();

        Thread.sleep(startAt.toEpochMilli() - System.currentTimeMillis());
        Instant before = Instant.now();
        PyroscopeAgent.start(options);
        Instant after = Instant.now();
        System.out.println("collecting " + before + " " + after);

        Thread.sleep(runForMillis);
        PyroscopeAgent.stop();
        System.out.println("finished");
    }

    private static void workloadA() {
        while (true) {
            burn();
        }
    }

    private static void workloadB() {
        while (true) {
            burn();
        }
    }

    private static void burn() {
        long value = sink;
        for (int i = 0; i < 10_000_000; i++) {
            value = value * 1664525 + 1013904223;
        }
        sink = value;
    }
}
