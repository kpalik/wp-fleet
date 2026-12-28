set -eu
mkdir -p /run/sshd
ssh-keygen -q -t ed25519 -N '' -f /run/ssh_host_ed25519_key
chown 33:33 /var/www/html
install -o root -g root -m 0644 /run/lab/client.pub /etc/ssh/lab.pub
exec /usr/sbin/sshd -D -e -h /run/ssh_host_ed25519_key -o AllowUsers=fleet -o AuthenticationMethods=publickey -o AuthorizedKeysFile=/etc/ssh/lab.pub -o PasswordAuthentication=no -o PermitRootLogin=no -o DisableForwarding=yes -o PermitTTY=no
