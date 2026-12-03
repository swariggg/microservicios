FROM maven:3.9-eclipse-temurin-21 AS build
WORKDIR /app
COPY pom.xml .
RUN mvn -q dependency:copy-dependencies -DoutputDirectory=lib
COPY Main.java .
RUN javac -cp "lib/*" -d out Main.java

FROM eclipse-temurin:21-jre-alpine
WORKDIR /app
COPY --from=build /app/lib lib
COPY --from=build /app/out out
VOLUME /data
ENV DB_PATH=/data/auth.db
EXPOSE 8001

CMD ["java", "-Xmx256m", "-cp", "out:lib/*", "Main"]
