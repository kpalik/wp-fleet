FROM fleet-tools:latest
RUN apk add --no-cache age openssh-client curl python3 tar
WORKDIR /src
ENTRYPOINT ["sleep","infinity"]
