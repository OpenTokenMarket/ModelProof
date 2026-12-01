"""Whitespace-tolerant replace: runs of spaces/tabs inside a line match any run."""
import re, sys
def edit(path, pairs):
    s = open(path).read()
    for old, new in pairs:
        pat = re.escape(old)
        pat = re.sub(r'(?:\\ |\\\t)+', r'[ \\t]+', pat)
        m = re.search(pat, s)
        assert m, (path, old[:80])
        s = s[:m.start()] + new + s[m.end():]
    open(path, 'w').write(s)
