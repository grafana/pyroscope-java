package io.pyroscope.javaagent.config;

import org.junit.jupiter.api.Test;

import java.util.HashMap;
import java.util.Map;

import static java.util.Collections.emptyMap;
import static org.junit.jupiter.api.Assertions.*;

class AppNameTest {
    @Test
    void withoutLabels() {
        AppName app = AppName.parse("test.app");
        assertEquals(app.name, "test.app");
        assertEquals(app.labels, emptyMap());
    }

    @Test
    void emptyLabels() {
        AppName app = AppName.parse("test.app{}");
        assertEquals(app.name, "test.app");
        assertEquals(app.labels, emptyMap());
    }

    @Test
    void singleLabel() {
        AppName app = AppName.parse("test.app{foo=bar}");
        assertEquals(app.name, "test.app");
        assertEquals(app.labels, mapOf("foo", "bar"));
    }

    @Test
    void twoLabels() {
        AppName app = AppName.parse("test.app{foo=bar,fiz=baz}");
        assertEquals(app.name, "test.app");
        assertEquals(app.labels, mapOf("foo", "bar", "fiz", "baz"));
        assertEquals("test.app{fiz=baz,foo=bar}", app.toString());
    }

    @Test
    void emptyKey() {
        AppName app = AppName.parse("test.app{=bar , fiz=baz}");
        assertEquals(app.name, "test.app");
        assertEquals(app.labels, mapOf("fiz", "baz"));
    }

    @Test
    void emptyValue() {
        AppName app = AppName.parse("test.app{foo= , fiz=baz}");
        assertEquals(app.name, "test.app");
        assertEquals(app.labels, mapOf("fiz", "baz"));
    }

    @Test
    void noEqSign() {
        AppName app = AppName.parse("test.app{foo= , fiz=baz}");
        assertEquals(app.name, "test.app");
        assertEquals(app.labels, mapOf("fiz", "baz"));
    }

    @Test
    void builderKeepsValidLabel() {
        AppName app = new AppName.Builder("test.app")
            .addLabel("foo", "bar")
            .build();
        assertEquals(mapOf("foo", "bar"), app.labels);
        assertEquals("test.app{foo=bar}", app.toString());
    }

    @Test
    void builderRejectsInvalidKey() {
        AppName app = new AppName.Builder("test.app")
            .addLabel("bad{key", "goodvalue")
            .build();
        assertEquals(emptyMap(), app.labels);
        assertEquals("test.app", app.toString());
    }

    @Test
    void builderRejectsEmptyKey() {
        AppName app = new AppName.Builder("test.app")
            .addLabel("", "val")
            .build();
        assertEquals(emptyMap(), app.labels);
        assertEquals("test.app", app.toString());
    }

    @Test
    void builderRejectsInvalidValue() {
        AppName app = new AppName.Builder("test.app")
            .addLabel("goodkey", "bad,value")
            .build();
        assertEquals(emptyMap(), app.labels);
        assertEquals("test.app", app.toString());
    }

    @Test
    void builderRejectsEmptyValue() {
        AppName app = new AppName.Builder("test.app")
            .addLabel("goodkey", "")
            .build();
        assertEquals(emptyMap(), app.labels);
        assertEquals("test.app", app.toString());
    }

    @Test
    void builderRejectsInvalidLabelWithoutDroppingValidOnes() {
        AppName app = new AppName.Builder("test.app")
            .addLabel("foo", "bar")
            .addLabel("bad{key", "goodvalue")
            .addLabel("goodkey", "bad=value")
            .addLabel("fiz", "baz")
            .build();
        assertEquals(mapOf("foo", "bar", "fiz", "baz"), app.labels);
        assertEquals("test.app{fiz=baz,foo=bar}", app.toString());
    }

    @Test
    void builderAddLabelsRejectsInvalidEntries() {
        Map<String, String> labels = new HashMap<>();
        labels.put("foo", "bar");
        labels.put("bad}key", "goodvalue");
        labels.put("goodkey", "");

        AppName app = new AppName.Builder("test.app")
            .addLabels(labels)
            .build();
        assertEquals(mapOf("foo", "bar"), app.labels);
        assertEquals("test.app{foo=bar}", app.toString());
    }

    @Test
    void builderAddLabelIfAbsentRejectsInvalidEntries() {
        AppName app = new AppName.Builder("test.app")
            .addLabel("foo", "bar")
            .addLabelIfAbsent("foo", "other")
            .addLabelIfAbsent("bad key", "goodvalue")
            .build();
        assertEquals(mapOf("foo", "bar"), app.labels);
        assertEquals("test.app{foo=bar}", app.toString());
    }

    private static Map<String, String> mapOf(String ...ss) {
        HashMap<String, String> res = new HashMap<>();
        for (int i = 0; i < ss.length; i+=2) {
            res.put(ss[i], ss[i + 1]);
        }
        return res;
    }
}