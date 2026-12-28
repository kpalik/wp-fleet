import sys
import tkinter as tk
from tkinter import ttk
sys.path.insert(0,"/src/deploy")
import panel
import fleetctl

calls=[]
def api(method,path,*args):
    calls.append((method,path))
    if path=="wordfence" or path.startswith("execution?"):return {}
    if path=="queue":return []
    if path=="session":return {"locked":False,"expires":"2027-01-01T10:00:00Z"}
    if path=="hosts":return []
    if path=="sites":return [dict(id=1,home="https://test.invalid",path="/srv/wp",host="test.invalid",runtime=None,wp_version="test",layout="bedrock",last_seen=1,backup=True,backup_hours=24,profile="bedrock",update=False,version=1)]
    if path=="profiles":return [{"name":"bedrock","layout":"bedrock"}]
    if path=="automation":return {}
    if path=="details?id=1":return dict(home="test",title="demo",siteurl="url",admin_email="test@example.invalid",admins=[],runtime={})
    raise AssertionError(path)

def walk(widget):
    yield widget
    for child in widget.winfo_children():
        yield from walk(child)

def check(root):
    root.update()
    def button(text):
        return next(w for w in walk(root) if isinstance(w,ttk.Button) and w.cget("text")==text)
    token=next(w for w in walk(root) if isinstance(w,ttk.Entry) and w.cget("show")=="•")
    token.insert(0,"synthetic-only")
    button("Zapisz klucz").invoke()
    assert ("PUT","wordfence") in calls and not token.get()
    listing=next(w for w in walk(root) if isinstance(w,ttk.Treeview))
    listing.selection_set("1")
    button("Szczegóły strony").invoke()
    button("Edytuj plan").invoke()
    root.update()
    check=next(w for w in walk(root) if isinstance(w,ttk.Checkbutton) and w.cget("text")=="Aktualizacje WP Fleet")
    assert check.instate(["disabled"])
    button("Zapisz plan").invoke()
    assert ("PUT","automation") in calls and ("GET","details?id=1") in calls
    root.destroy()
    print("PASS panel: sites, details, Bedrock update lock, save")

tk.Tk.mainloop=check
panel.messagebox.askyesno=lambda *a,**k: True
panel.show(api,None,None)
