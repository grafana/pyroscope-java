package io.pyroscope;

import org.junit.jupiter.api.Assertions;
import org.junit.jupiter.api.Test;

import java.io.File;
import java.io.IOException;
import java.util.ArrayList;
import java.util.List;

public class ConcurrentUsageTest {

    @Test
    public void runConcurrently() throws IOException {
        int iterations = 10;
        // Use the JVM running this test, not whatever `java` is first on PATH.
        String javaBinary = new File(new File(System.getProperty("java.home"), "bin"), "java").getAbsolutePath();
        List<Process> processes = new ArrayList<>();
        for (int i = 0; i < iterations; i++) {
            Process process = new ProcessBuilder(
                javaBinary, "-cp", System.getProperty("java.class.path"), TestApplication.class.getName()
            ).inheritIO().start();
            processes.add(process);
        }

        processes.parallelStream().forEach(p -> {
            int exitCode = 0;
            try {
                exitCode = p.waitFor();
            } catch (InterruptedException e) {
                Assertions.fail("could not get process status", e);
            }
            if (exitCode != 0) {
                Assertions.fail("process failed with exit code: " + exitCode);
            }
        });
    }
}

