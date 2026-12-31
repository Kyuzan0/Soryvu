"""Exercise two isolated receivers against the Go test server."""
import sys
from playwright.sync_api import sync_playwright

url, control = sys.argv[1:]
with sync_playwright() as pw:
    browser = pw.chromium.launch(channel="msedge", args=["--no-proxy-server", "--mute-audio"])
    errors = []
    controller = pw.request.new_context()
    def action(path):
        return controller.get(control + "/" + path).text()
    def wait(page, condition):
        for _ in range(100):
            if page.evaluate(condition):
                return
            page.wait_for_timeout(60)
        raise AssertionError((condition, page.inner_text("#status"), errors))
    def join():
        page = browser.new_page(ignore_https_errors=True,viewport={"width": 390, "height": 820}, has_touch=True)
        page.on("pageerror", lambda e: errors.append(str(e)))
        page.set_default_timeout(6000)
        page.goto(url)
        page.click("#join")
        wait(page, "session.length > 0")
        return page
    rejected = join()
    assert rejected.evaluate("""() => {
        for(const drift of [-.06,.06]){
            let next=10
            for(let i=0;i<160;i++){
                const {at,rate}=align(10+i*.08+drift,next,.08)
                if(Math.abs(rate-1)>.01001)return false
                next=at+.08/rate
            }
            if(Math.abs(next-22.8-drift)>.0021)return false
        }
        return align(3,2,.08).at===3
    }""")
    action("reject")
    wait(rejected, "session === ''")
    rejected.close()
    first = join()
    assert first.inner_text("#code") == action("approve")
    action("play")
    wait(first, "seq > 13 && active.size > 0")
    second = join()
    assert second.inner_text("#code") == action("approve")
    wait(second, "seq > 13 && active.size > 0")
    for p in [first, second]:
        assert p.evaluate("ctx.state === 'running'")
        assert p.evaluate("document.body.scrollWidth <= innerWidth")
        print("queued", p.evaluate("seq"), "active", p.evaluate("active.size"))
    first.context.set_offline(True)
    wait(first, "document.getElementById('status').textContent.includes('terputus')")
    first.context.set_offline(False)
    wait(first, "active.size>0")
    action("pause")
    for p in [first, second]:
        wait(p, "active.size===0 && seq===0")
    import statistics
    for p in [first,second]:
        p.evaluate("""()=>{
            const enqueue=queue
            window.results=[]
            queue=function(packet){
                enqueue(packet)
                if(packet.bytes)results.push([(next-.01-ctx.currentTime)*1000,packet.target-ctx.currentTime,packet.bytes.byteLength])
            }
        }""")
    for mode in ["live","sync"]:
        action(mode)
        for p in [first,second]:
            wait(p,"results.length>=135")
            rows=p.evaluate("results.slice(15)")
            assert all(r[2]==1920 for r in rows)
            ms=statistics.median(r[0] for r in rows)
            print(mode,"queued ms",round(ms,1),"blocks",len(rows))
            assert 0 < ms < (95 if mode=="live" else 190)
        action("pause")
        for p in [first,second]:
            wait(p,"active.size===0 && seq===0")
            p.evaluate("window.results=[]")
    action("play")
    for p in [first, second]:
        wait(p, "active.size>0")
        p.click("#join")
        assert p.evaluate("active.size===0")
    assert not errors, errors
    browser.close()
