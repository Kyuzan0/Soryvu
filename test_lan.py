from playwright.sync_api import sync_playwright
import io,wave,re
data=io.BytesIO()
with wave.open(data,'wb') as f:
 f.setparams((1,2,8000,0,'NONE',''))
 f.writeframes(bytes(160000))
with sync_playwright() as p:
 b=p.chromium.launch(channel='msedge',args=['--no-proxy-server'])
 h=b.new_page(ignore_https_errors=True)
 h.goto('https://127.0.0.1:14317')
 h.click('#enable')
 h.set_input_files('#file',dict(name='test.wav',mimeType='audio/wav',buffer=data.getvalue()))
 h.click('#play',timeout=5000)
 h.wait_for_timeout(2300)
 s=b.new_page(ignore_https_errors=True)
 link=h.locator('a').first.inner_text()
 s.goto(link)
 s.click('#enable')
 s.wait_for_function('!!source',timeout=5000)
 for page in [h,s]:
  print(page.evaluate('[ctx.state,source!=null,document.querySelector("#info").textContent]'))
 assert s.evaluate("fetch('/reset',{method:'POST',headers:{room:cfg.key}}).then(r=>r.status)") == 403
 h.click('#play')
 s.wait_for_function('!source',timeout=3000)
 h.wait_for_timeout(500)
 assert h.evaluate('state.offset')==s.evaluate('state.offset')>0
 print('pause ok')
 h.click('#play')
 s.wait_for_function('!!source',timeout=3000)
 h.click('#reset')
 s.wait_for_function('!source && !state.offset',timeout=3000)
 print('resume/reset ok')
 b.close()
