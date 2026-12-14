// Run like finance-journal-browser.mjs (PLAYWRIGHT_MODULE and CHROMIUM_PATH).
import assert from 'node:assert/strict';
import { createServer } from 'node:http';
import { createServer as vite } from 'vite';
const { chromium } = await import(process.env.PLAYWRIGHT_MODULE || 'playwright');
let pic_code, origin;
const writes = [];
const api = createServer(async (req,res) => {
  res.setHeader('Access-Control-Allow-Origin', origin);
  res.setHeader('Access-Control-Allow-Credentials', 'true');
  res.setHeader('Content-Type', 'application/json');
  if (req.method === 'OPTIONS') { res.setHeader('Access-Control-Allow-Headers','Content-Type'); res.writeHead(204).end(); return; }
  if (!req.headers.cookie?.includes('myhis_guest_7=fixture')) { res.writeHead(401).end('{}'); return; }
  if (req.method === 'POST') {
    const data = await new Response(req,{headers:req.headers}).formData();
    writes.push([req.url,data.get('picId')]); res.writeHead(201).end('{}'); return;
  }
  if (req.url === '/guest/projects/7') res.end(JSON.stringify({project:{id:7,name:'Proyek A'},guest_name:'44312 / Nia',pic_code}));
  else res.end(JSON.stringify({entries:[],requests:[]}));
});
await new Promise(resolve => api.listen(0,'127.0.0.1',resolve));
process.env.FINANCE_AUTH_ORIGIN = process.env.VITE_API_URL = `http://127.0.0.1:${api.address().port}`;
let app,browser;
try {
  app = await vite({server:{host:'127.0.0.1',port:0,hmr:false}}); await app.listen();
  origin = `http://127.0.0.1:${app.httpServer.address().port}`;
  browser = await chromium.launch({executablePath:process.env.CHROMIUM_PATH});
  const context = await browser.newContext();
  await context.addCookies([{name:'myhis_guest_7',value:'fixture',url:origin}]);
  const page = await context.newPage(); page.setDefaultTimeout(10000);
  for (const code of ['0044312', undefined]) {
    pic_code = code;
    for (const feature of ['pengajuan-kas','pengeluaran-kas']) {
      await page.goto(`${origin}/tamu/proyek/7/${feature}`);
      const request = feature === 'pengajuan-kas';
      await page.getByRole(request ? 'link' : 'button',{name:'Add'}).click();
      const pic = page.getByLabel('PIC ID',{exact:false});
      assert.equal(await pic.inputValue(),code ?? '',feature);
      assert.equal(await pic.isEditable(),false,feature);
      if (code) {
        await page.getByLabel('Pengajuan Ke-').fill('1');
        await page.getByLabel('Nominal').fill('100');
        if (request) await page.getByLabel('Item Kebutuhan').fill(await page.locator('#cash-items option').first().getAttribute('value'));
        else {
          await page.getByRole('button',{name:'Kas Masuk'}).click();
          await page.getByLabel('Keterangan').fill('Tes');
          await page.locator('dialog input[type=file]').setInputFiles({name:'test.pdf',mimeType:'application/pdf',buffer:Buffer.from('%PDF-fixture')});
        }
        const posted = page.waitForResponse(res => res.request().method() === 'POST');
        await page.getByRole('button',{name:request ? 'Kirim pengajuan' : 'Save'}).click();
        assert.equal((await posted).status(),201);
        assert.deepEqual(writes.at(-1),[request ? '/guest/projects/7/cash-requests' : '/guest/projects/7/entries',code]);
      } else {
        assert.match(await page.getByRole('alert').innerText(),/PIC ID.*admin/i);
        assert.equal(await page.getByRole('button',{name:request ? 'Kirim pengajuan' : 'Save'}).isDisabled(),true);
      }
    }
  }
  await page.goto(`${origin}/form/pengajuan-kas?projectId=7`);
  await page.getByLabel('PIC ID').fill('manual');
  console.log('Guest cash forms and public input verified');
} finally { await browser?.close(); await app?.close(); api.closeAllConnections(); api.close(); }