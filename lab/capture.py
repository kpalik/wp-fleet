"""Capture actual Xvfb pixels from the offline Tk panel as PNG."""
import sys,ctypes as c,zlib,struct
from pathlib import Path
import tkinter as tk
from tkinter import ttk
sys.path.insert(0,"/src/deploy")
from demo import show,demo

def chunk(tag,body):
    return struct.pack(">I",len(body))+tag+body+struct.pack(">I",zlib.crc32(tag+body))
def save(root,name):
    root.update()
    w,h=root.winfo_width(),root.winfo_height()
    x=c.CDLL("libX11.so.6")
    x.XOpenDisplay.restype=c.c_void_p
    d=c.c_void_p(x.XOpenDisplay(None))
    x.XGetImage.restype=c.c_void_p
    image=c.c_void_p(x.XGetImage(d,c.c_ulong(root.winfo_id()),0,0,w,h,c.c_ulong(-1),2))
    if not image:raise ValueError("missing image")
    x.XGetPixel.restype=c.c_ulong
    data=bytearray()
    for y in range(h):
        data.append(0)
        for col in range(w):
            rgb=x.XGetPixel(image,col,y)
            data.extend((rgb>>16&255,rgb>>8&255,rgb&255))
    x.XDestroyImage(image)
    x.XCloseDisplay(d)
    Path("/shots/"+name+".png").write_bytes(b"\x89PNG\r\n\x1a\n"+chunk(b"IHDR",struct.pack(">IIBBBBB",w,h,8,2,0,0,0))+chunk(b"IDAT",zlib.compress(data))+chunk(b"IEND",b""))
def capture(root):
    root.update()
    tabs=next(w for w in root.winfo_children() if isinstance(w,ttk.Notebook))
    for n,name in [(0,"sites"),(3,"wordfence"),(2,"queue")]:
        tabs.select(n)
        save(root,name)
    root.destroy()
tk.Tk.mainloop=capture
show(demo,None,None)
