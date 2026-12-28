FROM wordpress:cli-php8.3@sha256:50ab25a2d8495c847057edad73787e26b8246c984d238090efe0cc001e93897c
USER root
RUN apk add --no-cache openssh-server openssh-keygen tar coreutils && adduser -D -u 33 -s /bin/sh fleet && passwd -d fleet
COPY host.sh /host.sh
ENTRYPOINT ["sh","/host.sh"]
