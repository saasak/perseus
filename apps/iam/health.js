const response = await fetch('http://127.0.0.1:3000/health', {
  signal: AbortSignal.timeout(4000),
  redirect: 'error',
});
if (response.status !== 204) process.exitCode = 1;
