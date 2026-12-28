FROM alpine:3.23@sha256:469c9ea410b9215eaee7976ba6c0639039b444be8e5d638f7abbada189971eb2
RUN apk add --no-cache python3 openssh-client openssl py3-cryptography
RUN adduser -D -u 10001 operator && mkdir -p /home/operator/.ssh && chown operator /home/operator/.ssh && chmod 700 /home/operator/.ssh
RUN mkdir /updates && chown operator /updates
WORKDIR /app
COPY fleetctl.py client.py recovery.py updater.py update.sh drafts.py ./
COPY launcher.py client-release.json ./
COPY web/ ./web/
USER operator
ENV HOME=/home/operator PYTHONDONTWRITEBYTECODE=1
ENTRYPOINT ["ssh-agent","-a","/tmp/agent.sock","python3","-u","client.py"]
