"""Disposable two-site test. Run only through sbx exec inside wp-fleet-dev."""
import secrets
import subprocess as sp
import tempfile
from pathlib import Path
import time

web = "wordpress:php8.3-apache@sha256:02ef7e6591ddaf2d34d17412c4b2119a49097a125739e59ff4cac4c7866e47e8"
db = "mariadb:11.4@sha256:a106fece95d9c406df814614fb6c7922df0687a04b38810c794223e12758eca0"
base = "fleet-" + secrets.token_hex(5)
containers, volumes, networks = [], [], []
root = Path.cwd()


def docker(*args, data=None, quiet=False):
    return sp.check_output(["docker", *args], input=data, stderr=sp.DEVNULL if quiet else None).decode().strip()


def start(*args):
    container = docker("run", "-d", *args)
    containers.append(container)
    return container


def execute(*args, **kw):
    return docker("exec", "-i", runner, *args, **kw)


def stage(name):
    print(name, flush=True)


def setup(side, temp):
    network = base + "-" + side
    docker("network", "create", "--internal", network)
    networks.append(network)
    if side == "source":
        docker("network", "connect", network, runner)
    vol = docker("volume", "create", network)
    volumes.append(vol)
    mount = vol + ":/var/www/html:nocopy"
    folder = temp / side
    folder.mkdir()
    (folder / "password").write_text(secrets.token_hex(32))
    (folder / "client.pub").write_text(execute("cat", "/tmp/client.pub") + "\n")
    for f in folder.iterdir():
        f.chmod(0o444)
    secrets_mount = str(folder) + ":/run/lab:ro"
    (temp / (side + ".root")).write_text(secrets.token_hex(32))
    mysql = start("--network", network, "--network-alias", "db",
                  "-v", secrets_mount, "-v", str(temp / (side+".root")) + ":/run/rootpw:ro",
                  "-e", "MARIADB_DATABASE=fleet", "-e", "MARIADB_USER=fleet",
                  "-e", "MARIADB_PASSWORD_FILE=/run/lab/password",
                  "-e", "MARIADB_ROOT_PASSWORD_FILE=/run/rootpw", db)
    if side == "source":
        docker("run", "--rm", "--network", "none", "-v", mount,
               "-v", str(root/"lab/wp-config.php")+":/config:ro",
               "--entrypoint", "sh", web, "-ec",
               "cp -a /usr/src/wordpress/. /var/www/html/; cp /config wp-config.php; chown -R 33:33 /var/www/html")
    ssh = start("--network", network, "--network-alias", side, "-v", mount, "-v", secrets_mount, "wpf-lab-host")
    apache = start("--network", network, "--network-alias", side+"-www", "-v", mount,
                   "-v", secrets_mount, "--entrypoint", "apache2-foreground", web)
    if side == "target":
        initial = docker("exec",ssh,"ls","-A","/var/www/html")
        if initial:
            raise RuntimeError("target not empty: "+initial[:120])
    for _ in range(90):
        try:
            docker("exec", mysql, "healthcheck.sh", "--connect", "--innodb_initialized", quiet=True)
            break
        except sp.CalledProcessError:
            time.sleep(1)
    else:
        raise RuntimeError("MariaDB not ready")
    # Pin the host key over Docker's control plane, not over an untrusted SSH session.
    key = docker("exec", ssh, "cat", "/run/ssh_host_ed25519_key.pub")
    execute("sh", "-c", "cat >> /tmp/known", data=(side+" "+key+"\n").encode())
    return [mysql, ssh, apache]


def run(temp):
    global runner
    control = base+"-control"
    docker("network", "create", "--internal", control)
    networks.append(control)
    runner = start("--network", control, "-v", "fleet-cache:/root/.cache/go-build", "-v", str(root)+":/src:ro", "wpf-lab-runner")
    keys = start("--network","none","wpf-lab-runner")
    docker("exec",keys,"age-keygen","-o","/tmp/identity",quiet=True)
    recipient=docker("exec",keys,"age-keygen","-y","/tmp/identity")
    execute("sh","-c","cat >/tmp/recipient",data=(recipient+"\n").encode())
    execute("sh", "-ec", """
    mkdir /backups
    echo test >/backups/.wp-fleet-volume
    ssh-keygen -q -t ed25519 -N '' -f /tmp/client
    cat >/tmp/config <<'EOF'
Host source target
    User fleet
    IdentityFile /tmp/client
    IdentitiesOnly yes
    StrictHostKeyChecking yes
    UserKnownHostsFile /tmp/known
    BatchMode yes
    ConnectTimeout 10
    ForwardAgent no
EOF
    """)
    stage("Starting isolated source and empty target")
    # The runner starts on a private bridge so it can switch networks.
    source = setup("source", temp)
    setup("target", temp)
    stage("Installing test WordPress")
    try:
        print(execute("python3", "-u", "lab/site.py", "backup"))
    except sp.CalledProcessError:
        docker("logs","--tail","6",source[1])
        raise
    docker("stop", "-t", "5", *source)
    docker("network", "disconnect", networks[1], runner)
    docker("network", "connect", networks[2], runner)
    private = sp.check_output(["docker","exec",keys,"cat","/tmp/identity"])
    execute("sh","-c","umask 077; cat >/tmp/identity",data=private)
    del private
    stage("Source stopped and disconnected. Restoring to empty target")
    print(execute("python3", "-u", "lab/site.py", "restore"))


with tempfile.TemporaryDirectory() as tmp:
    try:
        run(Path(tmp))
    finally:
        for cid in reversed(containers):
            docker("rm", "-fv", cid)
        for vol in volumes:
            docker("volume", "rm", vol)
        for network in networks:
            docker("network", "rm", network)
        stage("Disposed test containers, volumes and networks")
