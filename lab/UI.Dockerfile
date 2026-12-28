FROM alpine:3.23@sha256:469c9ea410b9215eaee7976ba6c0639039b444be8e5d638f7abbada189971eb2
RUN apk add --no-cache python3 python3-tkinter xvfb font-dejavu openssh-client openssl
WORKDIR /src
ENV DISPLAY=:88
CMD ["sh","-ec","Xvfb :88 -screen 0 1280x800x24 -nolisten tcp & sleep 1; python3 -B lab/panel_test.py"]
