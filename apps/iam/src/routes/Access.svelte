<script>
  let { admin, notice } = $props();
  let groups = $derived(Object.entries(Object.groupBy(admin.domains, row => row.service)));
</script>

<section>

  {#if notice === 'saved'}
    <p role="status">Changes saved.</p>
  {:else if notice === 'invalid'}
    <p role="alert">Couldn’t save. Check the details and make sure the domain is not assigned to another service.</p>
  {/if}
  <h2>Service access</h2>
  <p>Allowed opens the app to everyone. Protected requires sign-in and a grant. Changes apply to every domain of the service on the next request.</p>
  {#each groups as [service, entries] (service)}
    <form method="post" action="/manage" class="listing">
      <input type="hidden" name="action" value="policy" />
      <input type="hidden" name="service" value={service} />
      <div class="row heading">
        <strong>{entries[0].name}</strong>
        <span class={{ protected: entries[0].mode === 'protected' }}>
          {entries[0].mode === 'protected' ? 'Protected' : 'Allowed'}
        </span>
      </div>
      <small>{entries.map(row => row.host).join(', ')}</small>
      {#if entries[0].mode === 'protected'}
        <details>
          <summary>Change to Allowed</summary>
          <p>Anyone with the address will be able to open this app without signing in.</p>
          <button name="mode" value="allowed">Allow everyone</button>
        </details>
      {:else}
        <button name="mode" value="protected">Protect service</button>
      {/if}
    </form>
  {:else}
    <p>No registered services.</p>
  {/each}
  <details>
    <summary>Register service or add domains</summary>
    <p>Configure Caddy to check IAM first. Additional domains inherit the existing service policy.</p>
    <form method="post" action="/manage">
      <label>Service ID<input name="service" required placeholder="demo" /></label>
      <label>Domains, separated by spaces<input name="domains" required placeholder="demo.example.com" /></label>
      <label>New service access<select name="mode">
        <option value="allowed">Allowed · anyone can open</option>
        <option value="protected">Protected · grant required</option>
      </select></label>
      <button name="action" value="register">Save domains</button>
    </form>
  </details>
  <h2>Service grants</h2>
  <p>Grants only restrict access while a service is Protected.</p>
  {#each admin.grants as grant (grant.email + ':' + grant.service)}
    <form method="post" action="/manage" class="row">
      <input type="hidden" name="email" value={grant.email} />
      <input type="hidden" name="service" value={grant.service} />
      <span>{grant.email} · <strong>{grant.service}</strong></span>
      <button name="action" value="revoke">Revoke</button>
    </form>
  {:else}
    <p>No grants yet. The master also needs a grant for protected apps.</p>
  {/each}
  {#if groups.length}
    <form method="post" action="/manage">
      <label>Operator<select name="email">{#each admin.operators as user (user.email)}<option>{user.email}</option>{/each}</select></label>
      <label>Service<select name="service">{#each groups as [service] (service)}<option>{service}</option>{/each}</select></label>
      <button name="action" value="grant">Grant access</button>
    </form>
  {/if}
  <h2>App listings</h2>
  <p>Hiding an app only removes its launcher link.</p>
  {#each groups as [service, entries] (service)}
    <details class="listing">
      <summary>{entries[0].name} · {entries[0].visible ? 'Listed' : 'Hidden'}</summary>
      <p>{service} · {entries.map(row => row.host).join(', ')}</p>
      <form method="post" action="/manage">
        <input type="hidden" name="service" value={service} />
        <label>Display name<input name="name" required maxlength="64" value={entries[0].name} /></label>
        <label>Launcher<select name="mode">
          <option value="show" selected={entries[0].visible === 1}>Show when accessible</option>
          <option value="hide" selected={entries[0].visible === 0}>Hide from launcher</option>
        </select></label>
        <button name="action" value="listing">Save listing</button>
      </form>
    </details>
  {/each}
  <h2>Operators</h2>
  {#each admin.operators as user (user.email)}<p>{user.email}</p>{/each}
  <details>
    <summary>Add operator</summary>
    <form method="post" action="/manage">
      <label>Email<input name="email" type="email" required autocomplete="off" /></label>
      <label>Password (12–128 characters)<input name="password" type="password" required minlength="12" maxlength="128" autocomplete="new-password" /></label>
      <button name="action" value="add">Create operator</button>
    </form>
  </details>
</section>

<style>
  section { max-width:38rem; }
  .listing { margin:1rem 0; padding:1rem; background:#fffefa; border:1px solid #c9d1c9; border-radius:.5rem; }
  p { color:#526764; }
  button:hover { filter:brightness(.88); }
  h2 { margin:2rem 0 .75rem; border-top:1px solid #bec9c3; padding-top:1rem; font-size:1.15rem; }
  summary { cursor:pointer; font-weight:600; color:#115950; }
  p,span { overflow-wrap:anywhere; }
  form { display:grid; gap:.9rem; margin:1rem 0; }
  label { font-size:.92rem; font-weight:550; min-width:0; }
  input,select,button { display:block; font:inherit; width:100%; box-sizing:border-box; padding:.7rem; border:1px solid #879694; border-radius:.4rem; margin-top:.3rem; background:#fffefa; }
  button { cursor:pointer; border:0; color:white; background:#115950; }
  .heading { display:grid; }
  .heading span { font-size:.82rem; padding:.2rem .65rem; border-radius:1rem; color:#684714; background:#fff0c9; }
  .heading .protected { color:#115950; background:#deefe9; }
  small,strong { overflow-wrap:anywhere; }
  .row { grid-template-columns:1fr auto; align-items:center; }
  .row button { background:transparent; color:#92360e; border:1px solid; }
  [role=alert] { color:#92360e; }
</style>
