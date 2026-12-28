"""Disposable installer regression inside sbx only. Replaces remote shell with local Bash."""
import os
import secrets
import shutil
import subprocess as sp
import tempfile
import importlib.util
from pathlib import Path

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
        log=local("local","setup",(str(base/"storage")+"\n18453\n168\n").encode())
        local("local","setup")
        pilot.pair("local",profile,password)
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
        call("POST","lock")
        assert call("GET","session")["locked"]
        print("PASS installer, rerun, pair, encrypted key, init, unlock, storage, hosting, profiles, key import, lock")
    finally:
        if (base/"storage").exists():
            docker("run","--rm","--network","none","-v",str(base/"storage")+":/test","alpine:3.23","chown",str(os.getuid()),"/test")
        for args in [("rm","-f",name),("volume","rm",name+"-data"),("image","rm",name+":pilot")]:
            sp.run(["docker",*args],stdout=sp.DEVNULL,stderr=sp.DEVNULL)
