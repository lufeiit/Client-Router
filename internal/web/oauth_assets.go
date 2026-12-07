package web

// oauthCallbackPage is the minimal page shown to the browser after the panel
// redirects back from the provider with auth_data in the query string. The
// page posts the captured auth_data to /api/oauth/finish and then redirects to
// the main UI with an active session.
const oauthCallbackPage = `<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>授权完成 · Router</title>
<style>
body{font-family:system-ui,-apple-system,"Segoe UI",Roboto,"PingFang SC","Microsoft YaHei",sans-serif;background:#0f1513;color:#e8eee9;display:flex;align-items:center;justify-content:center;min-height:100vh;margin:0}
.card{background:#17201d;border:1px solid #2a3a33;border-radius:14px;padding:32px 40px;text-align:center;max-width:420px;box-shadow:0 12px 40px rgba(0,0,0,.35)}
h1{font-size:20px;margin:0 0 8px}
p{color:#9db3a8;font-size:14px;margin:6px 0 20px}
.spinner{width:28px;height:28px;border:3px solid #2a3a33;border-top-color:#4fd1a5;border-radius:50%;margin:0 auto 16px;animation:spin 1s linear infinite}
@keyframes spin{to{transform:rotate(360deg)}}
</style>
</head>
<body>
<div class="card">
<div class="spinner"></div>
<h1>授权成功</h1>
<p>正在建立路由器管理会话，请稍候…</p>
</div>
<script>
(function () {
  var params = new URLSearchParams(window.location.search);
  var authData = params.get('auth_data') || params.get('token') || '';
  if (!authData) {
    document.querySelector('h1').textContent = '授权失败';
    document.querySelector('p').textContent = '未收到面板回调凭证，请返回管理页重试。';
    return;
  }
  fetch('/api/oauth/finish', {
    method: 'POST',
    headers: {'Content-Type': 'application/json'},
    body: JSON.stringify({auth_data: authData})
  }).then(function (res) {
    if (!res.ok) { throw new Error('finish failed'); }
    return res.json();
  }).then(function (data) {
    try { localStorage.setItem('router_csrf', data.csrf_token || ''); } catch (e) {}
    window.location.replace('/');
  }).catch(function () {
    document.querySelector('h1').textContent = '授权失败';
    document.querySelector('p').textContent = '无法完成登录，请返回管理页重试。';
  });
})();
</script>
</body>
</html>`
