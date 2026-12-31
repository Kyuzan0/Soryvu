const http = require('node:https')
const os = require('node:os')
const fs = require('node:fs')
const {randomBytes} = require('node:crypto')
const port = Number(process.env.SORYVU_PORT || 4317)
const maxUpload = 32 * 1024 * 1024
const pageHtml = fs.readFileSync(__dirname + '/index.html', 'utf8')
const key = randomBytes(12).toString('hex')
const addresses = Object.entries(os.networkInterfaces()).filter(([name])=>!/^VMware Network Adapter/.test(name)).flatMap(([,interfaces])=>interfaces)
  .filter(i => i.family === 'IPv4' && /^(10\.|192\.168\.|172\.(1[6-9]|2\d|3[01])\.)/.test(i.address))
  .map(i => i.address)
const links = addresses.map(ip => 'https://' + ip + ':' + port + '/join/' + key)
let track, version = 0, start = 0, offset = 0, name = ''
const peers = new Map()
function serve(req,res) {
  const local = req.socket.localAddress === '127.0.0.1'
  const host = local && req.headers.host === '127.0.0.1:' + port
  const path = req.url
  res.setHeader('Cache-Control','no-store')
  res.setHeader('Cross-Origin-Resource-Policy','same-origin')
  res.setHeader('Referrer-Policy','no-referrer')
  res.setHeader('X-Content-Type-Options','nosniff')
  res.setHeader('Content-Security-Policy',"default-src 'self'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; frame-ancestors 'none'")
  function fail(code=403) { res.writeHead(code); res.end() }
  if (host && path === '/' || path === '/join/' + key) {
    res.setHeader('Content-Type','text/html; charset=utf-8')
    return res.end(pageHtml
      .replace('ROOM_CONFIG',JSON.stringify({key,host:host && path==='/',links:host?links:[]})))
  }
  if(req.headers.room !== key) return fail()
  if(path === '/state'){
    const now = Date.now()
    if(req.headers.peer) peers.set(req.headers.peer,now)
    for(const [id,t] of peers) if(now-t>3500) peers.delete(id)
    return res.end(JSON.stringify({now,name,version,start,offset,count:peers.size}))
  }
  if(path === '/audio' && track) return res.end(track)
  if(!host || req.method !== 'POST' || req.headers.origin !== 'https://127.0.0.1:'+port) return fail()
  if(path === '/load'){
    if(!(Number(req.headers['content-length']) <= maxUpload)) return fail(413)
    const chunks=[]
    let total=0, aborted=false
    req.on('data',c=>{
      total+=c.length
      if(total>maxUpload){ aborted=true; fail(413); req.destroy(); return }
      chunks.push(c)
    })
    return req.on('end',()=>{
      if(aborted) return
      track=Buffer.concat(chunks)
      name=req.headers.title
      version++
      start=offset=0
      res.end()
    })
  }
  if(!track) return fail(409)
  if(path==='/play' && !start) start=Date.now()+1500
  if(path==='/pause' && start){
    offset+=Math.max(0,Date.now()-start)
    start=0
  }
  if(path==='/reset') start=offset=0
  res.end()
}
for(const ip of ['127.0.0.1',...addresses]) http.createServer({minVersion:'TLSv1.3',key:fs.readFileSync(process.env.SORYVU_TLS_KEY),cert:fs.readFileSync(process.env.SORYVU_TLS_CERT)},serve).listen(port,ip)
console.log('Soryvu https://127.0.0.1:'+port)
