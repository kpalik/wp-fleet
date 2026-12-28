"""Isolated round trip using the real age and age-keygen binaries from the lab."""
from pathlib import Path
import tempfile
import subprocess as sp
import sys
import os

sys.path.insert(0,"/src/deploy")
import recovery as r

with tempfile.TemporaryDirectory() as work:
    root=Path(work)
    home=root/"first"
    other=root/"second"
    r.DEST=root/"backups"
    r.DEST.mkdir()
    password=os.urandom(24)
    for folder in (home,other):
        (folder/".ssh").mkdir(parents=True)
    (home/"profile").mkdir()
    for f in r.FILES:
        (home/f).write_bytes(b"fixture")
    (home/"profile/port").write_text("18888")
    (home/".ssh/config").write_text("""Host fleet-control
    HostName demo.example
    User demo
    Port 22
    IdentityFile ~/.ssh/control
    IdentitiesOnly yes
    ForwardAgent no
    ConnectTimeout 12
    ServerAliveInterval 30
    ServerAliveCountMax 3
""")
    legacy=r.save(home,password)
    settings=r.age_settings(home,password)
    assert settings("age-status")=={}
    dest=r.DEST
    r.DEST=root/"missing"
    try:settings("age-create")
    except OSError:pass
    else:raise AssertionError()
    encrypted=(home/"profile/age.bin").read_bytes()
    r.DEST=dest
    result=settings("age-create")
    assert result==settings("age-create") and result["snapshot"]!=legacy
    assert encrypted==(home/"profile/age.bin").read_bytes()
    recipient=result["recipient"]
    src=r.DEST/result["snapshot"]
    msg=os.urandom(1024)
    ciphertext=sp.check_output(["/bin/age","-r",recipient],input=msg)
    r.restore(other,src,password)
    assert r.age_settings(other,password)("age-status")["recipient"]==recipient
    r.export_age(other,password)
    key=r.DEST/"fleet-restore.key"
    assert key.read_bytes().strip() not in src.read_bytes()
    assert r.age_private(encrypted,password).private_bytes_raw() not in encrypted
    assert sp.check_output(["/bin/age-keygen","-y",key]).decode().strip()==recipient
    assert sp.check_output(["/bin/age","-d","-i",key],input=ciphertext)==msg
    try:r.export_age(other,password)
    except FileExistsError:pass
    else:raise AssertionError()
    print("PASS age X25519, failed snapshot retry, portable encrypted profile, restored identity, decryption")
