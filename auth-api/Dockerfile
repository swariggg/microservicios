# Etapa 1: descarga el driver de SQLite y compila
FROM maven:3.9-eclipse-temurin-21 AS build
WORKDIR /app
COPY pom.xml .
RUN mvn -q dependency:copy-dependencies -DoutputDirectory=lib
COPY Main.java .
RUN javac -cp "lib/*" -d out Main.java

# Etapa 2: solo el JRE para ejecutar (imagen mas liviana)
FROM eclipse-temurin:21-jre-alpine
WORKDIR /app
COPY --from=build /app/lib lib
COPY --from=build /app/out out
RUN mkdir /data
ENV DB_PATH=/data/auth.db
EXPOSE 8001
# -Xmx128m: limita la memoria para la capa gratuita de AWS
CMD ["java", "-Xmx128m", "-cp", "out:lib/*", "Main"]
