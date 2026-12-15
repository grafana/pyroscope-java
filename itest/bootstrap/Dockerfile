FROM eclipse-temurin:21-jdk@sha256:a23dfdaf46f0fed2a5332565fe504fc02cfe0149ca68f6a58722ab96020cf68d AS builder

WORKDIR /app
ADD gradlew build.gradle settings.gradle gradle.properties /app/
ADD gradle gradle
RUN ./gradlew --no-daemon --version
ADD agent agent
ADD async-profiler-grafana-fork-dist async-profiler-grafana-fork-dist
ADD demo/build.gradle demo/

RUN ./gradlew --no-daemon shadowJar
COPY itest/bootstrap/BootstrapCheck.java /app/itest/bootstrap/BootstrapCheck.java
RUN javac --release 11 itest/bootstrap/BootstrapCheck.java

FROM alpine:3.23.3 AS runner
RUN apk add openjdk11-jre-headless

WORKDIR /app
COPY --from=builder /app/agent/build/libs/pyroscope.jar /app/pyroscope.jar
COPY --from=builder /app/itest/bootstrap/BootstrapCheck.class /app/BootstrapCheck.class

ENV PYROSCOPE_AGENT_ENABLED=false

CMD ["java", "-javaagent:/app/pyroscope.jar", "BootstrapCheck"]
