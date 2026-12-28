"""Local pilot panel. Only public key material is returned by the server."""
import json
from datetime import datetime
from pathlib import Path
import tkinter as tk
from tkinter import ttk, filedialog, messagebox
from urllib.parse import quote


def stamp(value):
    return datetime.fromtimestamp(value).strftime("%d.%m %H:%M") if value else "—"


def show(api, decrypt, read_identity):
    root=tk.Tk()
    root.title("WP Fleet   /   Panel operatora")
    root.geometry("1160x740")
    root.minsize(940,620)
    style=ttk.Style()
    style.theme_use("clam")
    style.configure(".",font=("DejaVu Sans",10))
    style.configure("Treeview",rowheight=33,background="white",fieldbackground="white")
    style.configure("Treeview.Heading",font=("DejaVu Sans",10,"bold"),padding=7)
    style.configure("TButton",padding=(10,6))
    style.configure("TNotebook.Tab",padding=(16,8))
    def error(kind,value,trace):
        messagebox.showerror("WP Fleet",str(value)[:300],parent=root)
    root.report_callback_exception=error
    top=tk.Frame(root,bg="#10263e",padx=20,pady=14)
    top.pack(fill="x")
    tk.Label(top,text="WP Fleet",fg="white",bg="#10263e",font=("DejaVu Sans",18,"bold")).pack(side="left")
    status=tk.StringVar()
    tk.Label(top,textvariable=status,fg="#ade9d8",bg="#10263e",padx=18).pack(side="left")
    tabs=ttk.Notebook(root)
    tabs.pack(fill="both",expand=True,padx=15,pady=14)
    sites,hosts,form=[ttk.Frame(tabs,padding=12) for _ in range(3)]
    jobs,security=[ttk.Frame(tabs,padding=16) for _ in range(2)]
    for frame,title in [(sites,"Witryny"),(hosts,"Serwery"),(jobs,"Kolejka"),(security,"Wordfence"),(form,"Dodaj serwer")]:
        tabs.add(frame,text=title)
    def grid(parent,cols):
        table=ttk.Treeview(parent,columns=list(cols),show="headings",height=10,selectmode="browse")
        for key,width in cols.items():
            table.heading(key,text=key)
            table.column(key,width=width,minwidth=60)
        table.pack(fill="both",expand=True)
        return table
    listing=grid(sites,{"Witryna":218,"Serwer":145,"Typ":82,"WP":65,"PHP WWW":90,"PHP CLI":85,"Kopia":83,"Aktualizacje":110,"Odczyt":112})
    servers=grid(hosts,{"Adres":200,"Login":140,"SSH":70,"Stan":90,"Skan":90,"Ostatnio":112,"Następny":112,"Katalogi":200})
    cache={}
    journal=grid(jobs,{"ID":55,"Witryna":195,"Zadanie":90,"Stan":90,"Termin":104,"Wynik":160,"Archiwum":290})
    ttk.Label(jobs,text="Ostatnie 100 zadań. Stan unknown blokuje kolejne operacje na koncie do sprawdzenia wyniku.",padding=8).pack(anchor="w")
    feed=tk.StringVar()
    ttk.Label(security,text="Wordfence Intelligence",font=("DejaVu Sans",18,"bold")).pack(anchor="w",pady=(10,8))
    ttk.Label(security,text="Production Feed  /  API v3    •    Odświeżanie co godzinę podczas aktywnej sesji").pack(anchor="w")
    ttk.Label(security,textvariable=feed,foreground="#006658",font=("DejaVu Sans",11,"bold")).pack(anchor="w",pady=24)
    ttk.Label(security,text="Nowy klucz API").pack(anchor="w")
    token_box=ttk.Entry(security,show="•",width=62,exportselection=False)
    token_box.pack(anchor="w",pady=8,ipady=4)
    ttk.Label(security,text="Klucz trafia do SQLCipher. Nie jest wyświetlany po zapisie. Do Wordfence nie wysyłamy listy witryn.").pack(anchor="w")
    def store_key():
        value=token_box.get().strip()
        token_box.delete(0,"end")
        if not value:raise ValueError("Wprowadź klucz API.")
        api("PUT","wordfence",value.encode())
        refresh()
    def forget():
        if messagebox.askyesno("Wordfence","Usunąć klucz i wyłączyć pobieranie aktualizacji Wordfence?"):
            api("DELETE","wordfence")
            refresh()
    bar=ttk.Frame(security)
    bar.pack(anchor="w",pady=20)
    ttk.Button(bar,text="Zapisz klucz",command=store_key).pack(side="left")
    ttk.Button(bar,text="Usuń klucz",command=forget).pack(side="left",padx=8)
    ttk.Separator(security).pack(fill="x",pady=14)
    ttk.Label(security,text="Zasady aktualizacji",font=("DejaVu Sans",12,"bold")).pack(anchor="w")
    ttk.Label(security,text="Tylko zatwierdzone komponenty i dokładne wydania wskazane jako poprawione.\nPrzed zmianą wymagana jest pełna kopia. Po zmianie sprawdzamy wersję i stronę przez HTTPS.\nBrak dopasowania nie potwierdza bezpieczeństwa strony.",justify="left").pack(anchor="w",pady=10)
    def refresh():
        for table in (listing,servers,journal):
            table.delete(*table.get_children())
        cache.clear()
        session=api("GET","session")
        if session["locked"]:
            token_box.delete(0,"end")
            feed.set("Baza zablokowana")
            status.set("Baza zablokowana")
            return
        status.set("Sesja do "+session["expires"][:16].replace("T"," ")+" UTC")
        wf=api("GET","wordfence")
        feed.set("Stan: "+str(wf.get("result","brak klucza"))+"    •    Ostatnia próba: "+stamp(wf.get("checked"))+"    •    Wydania: "+str(wf.get("count",0)))
        for j in api("GET","queue"):
            journal.insert("","end",values=tuple(j.get(k) or "—" for k in ("id","path","action","status"))+(stamp(j["due"]),j["code"] or "—",j["object"] or "—"))
        for h in api("GET","hosts"):
            servers.insert("","end",values=(h["address"],h["login"],h["port"],h["state"],h["result"],stamp(h["checked_at"]),stamp(h["next_check"]),", ".join(h["roots"])))
        for s in api("GET","sites"):
            runtime=s["runtime"] or {}
            web=runtime.get("php_web") or {}
            cache[str(s["id"])]=s
            listing.insert("","end",iid=str(s["id"]),values=(s["home"] or s["path"],s["host"],s["layout"],s["wp_version"] or "—",web.get("version","—"),runtime.get("php_cli","—"),f'{s["backup_hours"]} h' if s["backup"] else "—","GitHub Actions" if s["layout"]=="bedrock" else ("Tak" if s["update"] else "—"),stamp(s["last_seen"])))
    def unlock():
        token=api("POST","challenge")["challenge"]
        api("POST","unlock",decrypt(),token)
        refresh()
    def lock():
        api("POST","lock")
        for child in root.winfo_children():
            if isinstance(child,tk.Toplevel):
                child.destroy()
        refresh()
    for title,fn in [("Zablokuj",lock),("Odblokuj",unlock),("Odśwież",refresh)]:
        ttk.Button(top,text=title,command=fn).pack(side="right",padx=3)
    def selected():
        if not listing.selection():
            raise ValueError("Wybierz witrynę.")
        return cache[listing.selection()[0]]
    def details(event=None):
        s=selected()
        d=api("GET","details?id="+str(s["id"]))
        win=tk.Toplevel(root)
        win.title("Dane witryny")
        area=tk.Text(win,width=86,height=30,padx=14,pady=14,wrap="word")
        area.pack(fill="both",expand=True)
        area.insert("end",d["title"]+"\n"+d["home"]+"\nWordPress    "+d["siteurl"]+"\nKontakt    "+d["admin_email"]+"\n\nAdministratorzy\n")
        for user in d["admins"] or []:
            area.insert("end",user["user_login"]+"    "+user["user_email"]+"\n")
        r=d["runtime"] or {}
        web=r.get("php_web") or {}
        area.insert("end","\nPomiar PHP WWW    "+stamp(web.get("at"))+"\nŚcieżka    "+s["path"]+"\n\nWersje i dostępne wydania według pamięci podręcznej WP\n")
        for item in r.get("components",[]):
            area.insert("end",f'{item["type"]}    {item["slug"]}    {item["version"]}    {item["available"] or ""}\n')
        area.configure(state="disabled")
    def policy():
        s=selected()
        prev=api("GET","execution?id="+str(s["id"]))
        win=tk.Toplevel(root)
        win.title("Plan witryny")
        box=ttk.Frame(win,padding=20)
        box.pack()
        b,u=tk.BooleanVar(value=s["backup"]),tk.BooleanVar(value=s["update"])
        profile=tk.StringVar(value=s["profile"])
        interval=tk.StringVar(value=str(s["backup_hours"]))
        ttk.Label(box,text=s["home"] or s["path"],font=("DejaVu Sans",12,"bold")).pack(anchor="w")
        ttk.Checkbutton(box,text="Regularna kopia",variable=b).pack(anchor="w",pady=8)
        choices=["auto"]+[p["name"] for p in api("GET","profiles") if p["layout"]==s["layout"]]
        for label,var,options in [("Profil kopii",profile,choices),("Odstęp w godzinach",interval,["24","48"])]:
            ttk.Label(box,text=label).pack(anchor="w")
            ttk.Combobox(box,textvariable=var,values=options,state="readonly").pack(anchor="w",pady=4)
        ttk.Checkbutton(box,text="Aktualizacje WP Fleet",variable=u,state="normal" if s["layout"]=="classic" else "disabled").pack(anchor="w",pady=8)
        params={}
        for field,label in [("recipient","Publiczny klucz kopii age1…"),("health","Adres kontroli HTTPS"),("marker","Oczekiwany fragment strony"),("approved","Dozwolone, np. core, plugin:akismet, theme:twentytwentyfive, translations")]:
            ttk.Label(box,text=label).pack(anchor="w")
            val=prev.get(field,"")
            params[field]=tk.StringVar(value=", ".join(val) if isinstance(val,list) else val)
            ttk.Entry(box,textvariable=params[field],width=65).pack(anchor="w",pady=3)
        night=tk.BooleanVar(value=prev.get("night",False))
        ttk.Checkbutton(box,text="Także zwykłe aktualizacje w godzinach 00–05 UTC",variable=night).pack(anchor="w",pady=6)
        def save():
            config={k:v.get().strip() for k,v in params.items()}
            config["approved"]=[n.strip() for n in config["approved"].split(",") if n.strip()]
            if (b.get() or u.get()) and not messagebox.askyesno("Aktywacja","Uruchomić plan na tej witrynie? Pierwsze zadanie może ruszyć od razu. Potwierdź własność bazy i poprawność klucza kopii.",parent=win):return
            api("PUT","automation",json.dumps(dict(site_id=s["id"],version=s["version"],backup=b.get(),update=u.get(),profile=profile.get(),backup_hours=int(interval.get()),night=night.get(),**config)).encode())
            win.destroy()
            refresh()
        ttk.Label(box,text="Tylko dedykowana baza jednej witryny. Kopia zawiera wszystkie jej tabele.").pack(pady=5)
        ttk.Button(box,text="Zapisz plan",command=save).pack(anchor="e")
    listing.bind("<Double-1>",details)
    actions=ttk.Frame(sites,padding=6)
    actions.pack(fill="x")
    ttk.Button(actions,text="Szczegóły strony",command=details).pack(side="left")
    ttk.Button(actions,text="Edytuj plan",command=policy).pack(side="left",padx=5)
    ttk.Label(actions,text="Pilotaż    •    Sprawdź wyniki operacji w zakładce Kolejka").pack(side="right")
    entries={}
    form.columnconfigure(1,weight=1)
    for i,(name,title) in enumerate([("client","Klient"),("address","Adres serwera"),("port","Port SSH"),("login","Login SSH"),("host_key","Zweryfikowany klucz hosta"),("identity","Identyfikator klucza"),("roots","Pełne ścieżki oddzielone |"),("argv","PHP i WP-CLI")]):
        ttk.Label(form,text=title).grid(row=i,column=0,sticky="w",padx=5,pady=5)
        var=tk.StringVar()
        entries[name]=var
        ttk.Entry(form,textvariable=var).grid(row=i,column=1,sticky="ew",pady=3)
    hint=tk.StringVar()
    def suggest():
        h=api("GET","hosting?hostname="+quote(entries["address"].get(),safe=""))
        entries["port"].set(h["port"])
        entries["argv"].set(" ".join(h["argv"] or ["wp"]))
        hint.set("Wzorce do rozwinięcia na pełne ścieżki    "+", ".join(h.get("scan",[])))
    ttk.Button(form,text="Podpowiedz ustawienia",command=suggest).grid(row=1,column=2,padx=6)
    ttk.Label(form,textvariable=hint).grid(row=8,column=1,sticky="w")
    meta=tk.BooleanVar(value=False)
    ttk.Checkbutton(form,text="Zezwalam na uruchamianie WP-CLI i odczyt danych witryn w tych katalogach",variable=meta).grid(row=9,column=1,sticky="w",pady=8)
    keys=ttk.Frame(form)
    keys.grid(row=10,column=1,sticky="w")
    public=tk.Text(form,width=65,height=5,wrap="word")
    public.grid(row=11,column=1,sticky="ew",pady=8)
    def key(mode):
        body=b""
        if mode=="import":
            p=filedialog.askopenfilename(title="Wybierz klucz prywatny hostingu")
            if not p:return
            body=read_identity(Path(p))
        data=api("POST","keys?scope=individual&mode="+mode,body)
        entries["identity"].set(data["ref"])
        public.delete("1.0","end")
        public.insert("1.0",data["install"])
    ttk.Button(keys,text="Generuj Ed25519",command=lambda:key("generate")).pack(side="left")
    ttk.Button(keys,text="Importuj klucz",command=lambda:key("import")).pack(side="left",padx=4)
    ttk.Button(keys,text="Użyj domyślnego",command=lambda:entries["identity"].set("default")).pack(side="left")
    def submit():
        obj={k:v.get().strip() for k,v in entries.items()}
        obj["port"]=int(obj["port"] or "0")
        obj["roots"]=[p.strip() for p in obj["roots"].split("|")]
        obj["argv"]=obj["argv"].split()
        obj["read_metadata"]=meta.get()
        api("POST","hosts",json.dumps(obj).encode())
        for var in entries.values():var.set("")
        meta.set(False)
        public.delete("1.0","end")
        tabs.select(hosts)
        refresh()
    ttk.Button(form,text="Zapisz i zleć skan",command=submit).grid(row=12,column=1,sticky="e")
    refresh()
    root.mainloop()
