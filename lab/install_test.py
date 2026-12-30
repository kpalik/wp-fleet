"""Disposable installer regression inside sbx only. Replaces remote shell with local Bash."""
import os
import hashlib
import shlex
import sys
import secrets
import shutil
import subprocess as sp
import tempfile
import importlib.util
from pathlib import Path

sys.path.insert(0,str(Path('deploy').resolve()))
from client import connection_info
import updater

os.umask(0o077)
spec=importlib.util.spec_from_file_location("pilot",Path("deploy/fleetctl.py"))
pilot=importlib.util.module_from_spec(spec)
spec.loader.exec_module(pilot)
name="wp-fleet-lab-"+secrets.token_hex(4)
os.environ["FLEET_INSTANCE"]=name


def docker(*args):
    return sp.check_output(["docker",*args])


with tempfile.TemporaryDirectory() as work:
    base=Path(work)
    repo=base/"wp-fleet"
    repo.mkdir()
    for part in ["db","cmd","internal"]:
        shutil.copytree(part,repo/part)
    for part in [".dockerignore","Dockerfile","go.mod","install.sh"]:
        shutil.copyfile(part,repo/part)
    profile=base/"operator"
    password=secrets.token_hex(24).encode()
    def local(alias,action,payload=b""):
        return sp.check_output(["bash","install.sh",action],input=payload,cwd=repo)
    pilot.remote=local
    try:
        os.environ.pop("SSH_CONNECTION",None)
        log=local("local","setup",(str(base/"storage")+"\n18453\n168\n").encode())
        os.environ["SSH_CONNECTION"]="192.0.2.1 54000 192.0.2.2 2244"
        assert connection_info(local("local","client").decode().splitlines()[-1])[1]==2244
        del os.environ["SSH_CONNECTION"]
        info=local("local","client")
        line=next(x for x in info.decode().splitlines() if x.startswith("WPF1:"))
        assert line.encode() in log and connection_info(line)[3]==str(repo)
        assert connection_info(line)[1] > 0
        print("PASS installer handoff")
        local("local","setup")
        # Reproduce an interrupted pair before Docker creates the container.
        real=shutil.which("docker")
        wrapper=base/"docker"
        wrapper.write_text("""#!/bin/sh
if [ "$1" = info ] && [ "$2" = --format ]; then
    case "$LAB_CFS" in
      no) echo 'false false'; exit 0 ;;
      reject|other) echo 'true true'; exit 0 ;;
    esac
fi
if [ "$1" = run ] && [ "$2" = -d ]; then
    case " $* " in
      *" --cpus "*)
        case "$LAB_CFS" in
          other) echo 'synthetic unrelated failure' >&2; exit 125 ;;
          reject|no) echo 'docker: Error response from daemon: NanoCPUs can not be set, as your kernel does not support CPU CFS scheduler or the cgroup is not mounted' >&2; exit 125 ;;
        esac ;;
    esac
fi
exec "$LAB_DOCKER" "$@"
""")
        wrapper.chmod(0o700)
        os.environ.update(PATH=str(base)+":"+os.environ["PATH"],LAB_DOCKER=real,LAB_CFS="other")
        try:
            pilot.pair("local",profile,password)
            raise AssertionError("unrelated failure ignored")
        except sp.CalledProcessError as err:
            assert err.returncode==125
        assert not (profile/"initialized").exists()
        saved=(profile/"device.crt").read_bytes()
        assert (repo/"secrets/bootstrap/tls/device.crt").read_bytes()==saved
        try:
            pilot.pair("local",base/"different-device",password)
            raise AssertionError("different certificate accepted")
        except sp.CalledProcessError:
            assert (repo/"secrets/bootstrap/tls/device.crt").read_bytes()==saved
        os.environ["LAB_CFS"]=os.environ.get("TEST_CFS","reject")
        pilot.pair("local",profile,password)
        limits=docker("inspect","--format","{{.HostConfig.NanoCpus}} {{.HostConfig.Memory}}",name).strip()
        assert limits== (b"1000000000 536870912" if os.environ["LAB_CFS"]=="yes" else b"0 536870912"),limits
        print("PASS CFS",os.environ["LAB_CFS"],"resume with original certificate, reject different identity, keep memory limit")
        call=pilot.request(18453,profile,password)
        assert call("GET","session")["locked"]
        call("POST","unlock",pilot.decrypt(profile,password),call("POST","challenge")["challenge"])
        assert not call("GET","session")["locked"]
        assert call("GET","storage")["available_bytes"]>0
        assert call("GET","hosting?hostname=demo.lh.pl")["port"]==40022
        assert len(call("GET","profiles"))>=5
        private=base/"testkey"
        sp.run(["ssh-keygen","-q","-t","ed25519","-N","","-f",str(private)],check=True)
        result=call("POST","keys?mode=import&scope=default",pilot.read_identity(private))
        assert (base/"testkey.pub").read_text().startswith(result["public_key"])
        updater.lock_idle(call)
        assert call("GET","session")["locked"]
        if os.getenv("TEST_UPGRADE"):
            origin=base/"upstream"
            def git(folder,*args):
                return sp.check_output(["git","-c","user.name=Lab","-c","user.email=test@example.invalid",*args],cwd=folder).decode().strip()
            (repo/".gitignore").write_text("secrets/\n")
            git(repo,"init","-q","-b","main")
            git(repo,"add",".")
            git(repo,"commit","-qm","initial")
            git(repo,"clone","-q",str(repo),str(origin))
            git(repo,"remote","add","origin",str(origin))
            (origin/"revision").write_text("test")
            git(origin,"add","revision")
            git(origin,"commit","-qm","candidate")
            target=git(origin,"rev-parse","HEAD")
            script=Path("deploy/update.sh").read_text().replace("https://github.com/kpalik/wp-fleet.git",str(origin))
            pin=hashlib.sha256((profile/"server.crt").read_bytes()).hexdigest()
            def deploy(apply=False, script=script):
                args=["bash","-c",script,"test","apply" if apply else "check",target if apply else "-",pin]
                return updater.deploy(call,["bash","-c","cd "+shlex.quote(str(repo))+" && "+shlex.join(args)],target if apply else None)
            assert deploy()["latest"]==target
            try:
                deploy(True,script.replace('target=$(git rev-parse', 'expected=stale; target=$(git rev-parse'))
                raise AssertionError("stale revision accepted")
            except updater.UpdateError as e:
                assert str(e)==updater.ERRORS["changed"],e
            (repo/"untracked").touch()
            try:
                deploy()
                raise AssertionError("dirty worktree accepted")
            except updater.UpdateError as e:
                assert str(e)==updater.ERRORS["dirty"],e
            (repo/"untracked").unlink()
            cid=docker("inspect","-f","{{.Id}}",name)
            try:
                deploy(True,script.replace("echo READY","exit 1"))
                raise AssertionError("expected rollback")
            except updater.UpdateError as e:
                assert str(e)==updater.ERRORS["rollback"],e
            assert docker("inspect","-f","{{.Id}}",name)==cid
            assert call("GET","session")["locked"]
            assert deploy(True)["current"]==target
            assert git(repo,"rev-parse","HEAD")==target
            assert deploy()["image"]==target
            assert list((repo/"secrets/bootstrap/snapshots").glob("*.tar"))
            call("POST","unlock",pilot.decrypt(profile,password),call("POST","challenge")["challenge"])
            assert call("GET","storage")["available_bytes"]>0
            call("POST","lock")
            print("PASS dirty tree, failed activation rollback, image upgrade, snapshot, mTLS, database unlock")
        def denied():
            try:
                local("local","pair",saved)
                raise AssertionError("existing deployment accepted")
            except sp.CalledProcessError:
                pass
        denied()
        docker("rm","-f",name)
        denied()
        print("PASS refusal with existing container or database")
        print("PASS installer, rerun, pair, encrypted key, init, unlock, storage, hosting, profiles, key import, lock")
    finally:
        if "target" in locals():
            sp.run(["docker","image","rm",name+":previous",name+":build-"+target],stdout=sp.DEVNULL,stderr=sp.DEVNULL)
        if (base/"storage").exists():
            docker("run","--rm","--network","none","-v",str(base/"storage")+":/test","alpine:3.23","chown",str(os.getuid()),"/test")
        for args in [("rm","-f",name),("volume","rm",name+"-data"),("image","rm",name+":pilot")]:
            sp.run(["docker",*args],stdout=sp.DEVNULL,stderr=sp.DEVNULL)
