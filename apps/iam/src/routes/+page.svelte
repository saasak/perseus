<script>
  import Access from "./Access.svelte";
  let { data } = $props();
</script>

<svelte:head>
  <title>Operator access · Perseus Kluster</title>
</svelte:head>

<main class={{ dashboard: data.email }}>
  <header>
    <svg aria-hidden="true" width="46" height="46" viewBox="0 0 46 46">
      <path d="M5 33 17 10 38 16 26 37 17 10" stroke="currentColor" fill="none" stroke-width="1.5"/>
      <g fill="currentColor"><circle cx="5" cy="33" r="3"/><circle cx="17" cy="10" r="5"/><circle cx="38" cy="16" r="3"/><circle cx="26" cy="37" r="4"/></g>
    </svg>
    <strong>Perseus Kluster</strong>
    {#if data.email}
      <small>{data.email}</small>
      <form method="post" action="/logout"><button>Sign out</button></form>
    {/if}
  </header>
  {#if data.email}
    <h1>My apps</h1>
    <div class="apps">
      {#each data.apps as app (app.host)}
        <a href={'https://' + app.host + '/'} rel="noreferrer" data-sveltekit-reload>
          <div class="mark" aria-hidden="true">
            {#if app.service === 'solidcraft'}
              <svg width="32" height="32" viewBox="0 0 32 32" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linejoin="round">
                <path d="M16 2 29 9v14l-13 7-13-7V9z M3 9l13 7 13-7 M16 16v14 M10 13l13-7 M10 13v7l6 3"/>
              </svg>
            {:else}
              {app.name.slice(0, 1).toUpperCase()}
            {/if}
          </div>
          <div><strong>{app.name}</strong><small>{app.host}</small></div>
          <span aria-hidden="true">↗</span>
        </a>
      {:else}
        <p>No apps to show yet. Ask the cluster administrator for access.</p>
      {/each}
    </div>
    {#if data.admin}
      <details class="management" open={Boolean(data.notice)}>
        <summary>Access control</summary>
        <Access admin={data.admin} notice={data.notice} />
      </details>
    {/if}
  {:else}
    <h1>Operator sign in</h1>
    {#if data.host}<p>Continue to <strong>{data.host}</strong></p>{/if}
    <form method="post" action="/login">
      <input type="hidden" name="request" value={data.id ?? ''} />
      <label>Email<input name="email" type="email" autocomplete="username" required /></label>
      <label>Password<input name="password" type="password" autocomplete="current-password" required /></label>
      {#if data.failed}<p role="alert">Email or password incorrect.</p>{/if}
      <button>Sign in <span aria-hidden="true">→</span></button>
    </form>
  {/if}
</main>

<style>
  :global(body) { margin:0; color:#152e32; background:#f5f4ed; font: 1rem/1.5 system-ui,sans-serif; }
  main { max-width:24rem; margin:clamp(3rem,15vh,10rem) auto; padding:0 1.5rem; }
  header { display:flex; align-items:center; gap:.75rem; font-weight:650; color:#17645c; }
  h1 { font:normal clamp(2.2rem,8vw,3rem)/1.1 Georgia,serif; letter-spacing:-.04em; margin:3rem 0 1rem; }
  form { display:grid; gap:1.35rem; margin-top:2rem; }
  label { font-size:.92rem; font-weight:550; }
  input,button { box-sizing:border-box; width:100%; padding:.85rem 1rem; border-radius:.4rem; font:inherit; font-size:1rem; }
  input { margin-top:.4rem; border:1px solid #879694; background:#fffefa; }
  button { border:none; background:#115950; color:white; cursor:pointer; font-weight:600; }
  button:hover { background:#093e38; }
  button span { float:right; }
  .dashboard { max-width:58rem; margin:2rem auto 5rem; }
  .dashboard header { padding-bottom:1.4rem; border-bottom:1px solid #c9d1c9; flex-wrap:wrap; }
  .dashboard header strong { margin-right:auto; }
  .dashboard header form { margin:0; }
  .dashboard header button { font-size:.88rem; padding:.45rem .85rem; background:transparent; color:#115950; border:1px solid #93ada2; }
  .dashboard header button:hover { background:#e2ebe4; }
  small { display:block; font-size:.88rem; color:#526764; font-weight:400; overflow-wrap:anywhere; }
  .apps { display:grid; grid-template-columns:repeat(auto-fit,minmax(min(100%,23rem),1fr)); gap:1rem; margin:2rem 0 3rem; }
  a { display:grid; grid-template-columns:auto minmax(0,1fr) auto; gap:1.25rem; align-items:center; text-decoration:none; background:#fffefa; color:inherit; border:1px solid #c9d1c9; border-radius:.8rem; padding:1.5rem; }
  a:hover { border-color:#17645c; background:#fbfffa; }
  a strong { font-size:1.25rem; overflow-wrap:anywhere; }
  a span { color:#17645c; font-size:1.6rem; }
  .mark { width:3.75rem; height:3.75rem; display:grid; place-items:center; background:#115950; border-radius:.75rem; color:#f5f4ed; font:2rem Georgia,serif; }
  .management { border-top:1px solid #c9d1c9; padding:1.5rem 0; }
  summary { color:#115950; cursor:pointer; font-weight:650; }
  @media(max-width:36rem) {
    header small { order:1; width:100%; }
    a { padding:1rem; gap:.9rem; }
    .dashboard { margin-top:1rem; }
  }
  p { overflow-wrap:anywhere; }
  [role=alert] { color:#9b3012; margin:0; }
  :focus-visible { outline:3px solid #bf681e; outline-offset:3px; }
</style>
