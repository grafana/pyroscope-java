import io.pyroscope.javaagent.PyroscopeAgent;
import io.pyroscope.javaagent.config.Config;

import java.io.IOException;
import java.nio.file.Files;
import java.nio.file.Path;
import java.nio.file.Paths;
import java.time.Instant;

/**
 * Used by itest/timestamps_test.go: runs one of two workloads and starts profiling at the time that the test writes
 * to a file, in milliseconds since the epoch.
 */
public class ProfileTimestampsApp {
    private static volatile long sink;

    public static void main(String[] args) throws InterruptedException, IOException {
        String workload = args[0];
        Path startAtFile = Paths.get(args[1]);

        Thread worker = new Thread(workload.equals("a")
            ? ProfileTimestampsApp::workloadA
            : ProfileTimestampsApp::workloadB);
        worker.setDaemon(true);
        worker.start();
        PyroscopeAgent.Options options = new PyroscopeAgent.Options.Builder(Config.build()).build();

        System.out.println("ready");
        while (!Files.exists(startAtFile)) {
            Thread.sleep(10);
        }
        long startAt = Long.parseLong(new String(Files.readAllBytes(startAtFile)).trim());
        Thread.sleep(Math.max(0, startAt - System.currentTimeMillis()));
        Instant before = Instant.now();
        PyroscopeAgent.start(options);
        Instant after = Instant.now();
        System.out.println("collecting " + before + " " + after);
        worker.join();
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
