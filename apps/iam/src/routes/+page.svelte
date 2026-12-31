<script>
  import Passkeys from './Passkeys.svelte';
  import Access from './Access.svelte';
  import './dashboard.css';
  let { data } = $props();
  const titles = { apps: 'My apps', services: 'Services', operators: 'Operators' };
</script>

<svelte:head>
  <title>{data.email ? titles[data.view] : 'Operator sign in'} · Perseus Kluster</title>
</svelte:head>

{#snippet brand()}
  <div class="brand">
    <svg aria-hidden="true" width="46" height="46" viewBox="0 0 46 46">
      <path
        d="M5 33 17 10 38 16 26 37 17 10"
        stroke="currentColor"
        fill="none"
        stroke-width="1.5"
      />
      <g fill="currentColor"
        ><circle cx="5" cy="33" r="3" /><circle cx="17" cy="10" r="5" /><circle
          cx="38"
          cy="16"
          r="3"
        /><circle cx="26" cy="37" r="4" /></g
      >
    </svg>
    <strong>Perseus Kluster</strong>
  </div>
{/snippet}

{#if data.email}
  <div class="shell" data-sveltekit-reload>
    <aside>
      {@render brand()}
      <nav aria-label="Dashboard">
        <a href="/" aria-current={data.view === 'apps' ? 'page' : undefined}>
          <svg viewBox="0 0 24 24" aria-hidden="true"
            ><path d="M3 3h7v7H3zM14 3h7v7h-7zM3 14h7v7H3zM14 14h7v7h-7z" /></svg
          >My apps
        </a>
        {#if data.admin}
          <small>Access control</small>
          <a href="/?view=services" aria-current={data.view === 'services' ? 'page' : undefined}>
            <svg viewBox="0 0 24 24" aria-hidden="true"
              ><rect x="3" y="3" width="18" height="7" rx="2" /><rect
                x="3"
                y="14"
                width="18"
                height="7"
                rx="2"
              /><path d="M7 6.5h2M7 17.5h2" /></svg
            >Services
          </a>
          <a href="/?view=operators" aria-current={data.view === 'operators' ? 'page' : undefined}>
            <svg viewBox="0 0 24 24" aria-hidden="true"
              ><circle cx="9" cy="8" r="4" /><path
                d="M2 21v-2a7 6 0 0 1 14 0v2M16 4a4 4 0 0 1 0 8M18 15q4 1 4 6"
              /></svg
            >Operators
          </a>
        {/if}
      </nav>
      <div class="account">
        <small>{data.email}</small>
        <form method="post" action="/logout"><button class="quiet">Sign out</button></form>
      </div>
    </aside>
    <main>
      {#if data.admin && data.view !== 'apps'}
        <Access {data} />
      {:else}
        <h1>My apps</h1>
        <div class="apps">
          {#each data.apps as app (app.host)}
            <a href={'https://' + app.host + '/'} rel="noreferrer" data-sveltekit-reload>
              <div class="mark" aria-hidden="true">
                {#if app.service === 'solidcraft'}
                  <svg
                    width="32"
                    height="32"
                    viewBox="0 0 32 32"
                    fill="none"
                    stroke="currentColor"
                    stroke-width="1.5"
                    stroke-linejoin="round"
                  >
                    <path
                      d="M16 2 29 9v14l-13 7-13-7V9z M3 9l13 7 13-7 M16 16v14 M10 13l13-7 M10 13v7l6 3"
                    />
                  </svg>
                {:else}
                  {app.name.slice(0, 1).toUpperCase()}
                {/if}
              </div>
              <div><strong>{app.name}</strong><small>{app.host}</small></div>
              <span aria-hidden="true">↗</span>
            </a>
          {:else}
            <p>
              {#if data.admin}Register a service in Services to add its link here.{:else}Ask your
                cluster administrator for access to an app.{/if}
            </p>
          {/each}
        </div>
        <Passkeys keys={data.keys} />
      {/if}
    </main>
  </div>
{:else}
  <main class="login">
    {@render brand()}
    <h1>Operator sign in</h1>
    {#if data.host}<p>Continue to <strong>{data.host}</strong></p>{/if}
    <Passkeys />
    <form method="post" action="/login">
      <input type="hidden" name="request" value={data.id ?? ''} />
      <label>Email<input name="email" type="email" autocomplete="username" required /></label>
      <label
        >Password<input
          name="password"
          type="password"
          autocomplete="current-password"
          required
        /></label
      >
      {#if data.failed}<p role="alert">Email or password incorrect.</p>{/if}
      <button>Sign in <span aria-hidden="true">→</span></button>
    </form>
  </main>
{/if}
