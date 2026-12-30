"""Local encrypted form drafts. Entries never schedule work."""
import json
import os
import re
import time
from recovery import cipher

FIELDS={
    "config":set("server version title editClient editArgv editMetadata directories".split()),
    "host":set("address port login client host_key identity roots argv read_metadata install installed".split()),
    "policy":set("night profile backup update backup_hours recipient health marker approved selection site version title".split())
}


def storage(profile,password):
    path=profile/"drafts.bin"
    salt=path.read_bytes()[:16] if path.exists() else os.urandom(16)
    box=cipher(password,salt)

    def request(action,body):
        records={}
        if path.exists():
            records=json.loads(box.decrypt(path.read_bytes()[16:]))
        if action=="drafts":
            return sorted(records.values(),key=lambda d:d["at"],reverse=True)
        data=json.loads(body)
        idx=data["id"]
        if not re.fullmatch("[a-f0-9-]{36}",idx):
            raise ValueError()
        if action=="delete-draft":
            records.pop(idx,None)
        elif action=="save-draft":
            kind,values=data["kind"],data["values"]
            if kind not in FIELDS or not isinstance(values,dict) or not set(values)<=FIELDS[kind]:
                raise ValueError()
            if any(not isinstance(value,str) or len(value)>16384 or "PRIVATE KEY" in value or "AGE-SECRET-KEY-" in value for value in values.values()):
                raise ValueError()
            records[idx]=dict(id=idx,kind=kind,values=values,at=int(time.time()))
        else:
            raise ValueError()
        raw=json.dumps(records,ensure_ascii=False).encode()
        if len(raw)>300000:
            raise ValueError()
        tmp=path.with_suffix(".tmp")
        with tmp.open("wb") as file:
            file.write(salt+box.encrypt(raw))
            file.flush()
            os.fsync(file.fileno())
        tmp.replace(path)
        return {}
    return request
