<script>
  let { data } = $props();
  let query = $state('');
  let { admin, view, task, item, notice } = $derived(data);
  let services = $derived(
    Object.entries(Object.groupBy(admin.domains, (row) => row.service)).map(([id, entries]) => ({
      ...entries[0],
      id,
      hosts: entries.map((row) => row.host),
    })),
  );
  let isService = $derived(view === 'services');
  let rows = $derived(isService ? services : admin.operators);
  let selected = $derived(rows.find((row) => row.id === item));
  let byService = $derived(Object.groupBy(admin.grants, (grant) => grant.service));
  let byEmail = $derived(Object.groupBy(admin.grants, (grant) => grant.email));
  let grants = $derived((isService ? byService[item] : byEmail[selected?.email]) ?? []);
  let available = $derived(
    isService
      ? admin.operators.filter(
          (user) => !user.suspended && !grants.some((g) => g.email === user.email),
        )
      : services.filter((service) => !grants.some((g) => g.service === service.id)),
  );
  let matches = $derived(
    rows.filter((row) =>
      (isService ? [row.id, row.name, row.mode, ...row.hosts] : [row.email]).some((value) =>
        value.toLowerCase().includes(query.trim().toLowerCase()),
      ),
    ),
  );
  const warnings = {
    add: 'Use a unique email address and a password of 12–128 characters.',
    'create-service':
      'Check the service ID and domains. Each must be unique. Use Add domains for an existing service.',
    'add-domains':
      'Enter hostnames without paths. The IAM domain and domains assigned to another service are reserved.',
    invalid: 'Changes were not saved. Check the selection and try again.',
  };
  const path = (id, action) =>
    '/?' + new URLSearchParams({ view, ...(id && { item: id }), ...(action && { task: action }) });
</script>

{#snippet fields(action)}
  <input type="hidden" name="action" value={action} />
  <input type="hidden" name="view" value={view} />
  {#if task}<input type="hidden" name="task" value={task} />{/if}
  {#if selected}
    <input type="hidden" name="item" value={selected.id} />
    <input
      type="hidden"
      name={isService ? 'service' : 'email'}
      value={isService ? selected.id : selected.email}
    />
  {/if}
{/snippet}

{#snippet domains()}
  <label
    >Domains
    <textarea name="domains" rows="3" required placeholder="reports.example.com"></textarea>
    <small>Separate hostnames with commas or spaces. Include every alias you want covered.</small>
  </label>
{/snippet}

{#snippet badge(row)}
  <span class={['badge', { muted: row.suspended || row.mode === 'allowed' }]}>
    {isService
      ? row.mode === 'protected'
        ? 'Protected'
        : 'Allowed'
      : row.master
        ? 'Master'
        : row.suspended
          ? 'Suspended'
          : 'Active'}
  </span>
{/snippet}

{#if item || task}
  <a class="back" href={path()}>← {isService ? 'Services' : 'Operators'}</a>
{/if}
{#if notice === 'saved'}
  <p class="success" role="status">Changes saved.</p>
{:else if Object.hasOwn(warnings, notice)}
  <p role="alert">{warnings[notice]}</p>
{/if}

{#if task === 'new' && !item}
  <h1>{isService ? 'Register service' : 'Add operator'}</h1>
  <form class="editor" method="post" action="/manage">
    {#if isService}
      {@render fields('create-service')}
      <p>Register an existing Caddy site. DNS and routing stay unchanged.</p>
      <label
        >Service ID
        <input
          name="service"
          required
          maxlength="63"
          pattern="[a-z][a-z0-9\-]*"
          placeholder="reports"
        />
        <small>Start with a lowercase letter. Use lowercase letters, digits and hyphens.</small>
      </label>
      {@render domains()}
      <label
        >Access
        <select name="mode">
          <option value="allowed">Allowed · Anyone can open</option>
          <option value="protected">Protected · Sign-in and grant required</option>
        </select>
        <small>For Protected services, grant access to each operator, including yourself.</small>
      </label>
    {:else}
      {@render fields('add')}
      <label
        >Email<input type="email" name="email" required autocomplete="off" maxlength="254" /></label
      >
      <label
        >Password<input
          type="password"
          name="password"
          required
          minlength="12"
          maxlength="128"
          autocomplete="new-password"
        />
        <small
          >Use 12–128 characters. Share credentials securely. No invitation email is sent.</small
        >
      </label>
    {/if}
    <div class="actions">
      <button>{isService ? 'Register service' : 'Create operator'}</button><a href={path()}
        >Cancel</a
      >
    </div>
  </form>
{:else if selected}
  <div class="bar">
    <h1>{isService ? selected.name : selected.email}</h1>
    {@render badge(selected)}
  </div>
  {#if task === 'domains' && isService}
    <form class="editor" method="post" action="/manage">
      {@render fields('add-domains')}
      <h2>Add domains</h2>
      <p>The new domains will inherit this service’s access policy and grants.</p>
      {@render domains()}
      <div class="actions"><button>Add domains</button><a href={path(item)}>Cancel</a></div>
    </form>
  {:else if task === 'listing' && isService}
    <form class="editor" method="post" action="/manage">
      {@render fields('listing')}
      <h2>Edit launcher listing</h2>
      <label>Display name<input name="name" required maxlength="64" value={selected.name} /></label>
      <label
        >Visibility<select name="mode">
          <option value="show" selected={selected.visible === 1}>Show when accessible</option>
          <option value="hide" selected={selected.visible === 0}>Hide from My apps</option>
        </select></label
      >
      <p>Hiding a link leaves access unchanged.</p>
      <div class="actions"><button>Save listing</button><a href={path(item)}>Cancel</a></div>
    </form>
  {:else if task === 'allow' && isService && selected.mode === 'protected'}
    <form class="editor" method="post" action="/manage">
      {@render fields('policy')}
      <h2>Allow everyone?</h2>
      <p>
        Anyone will be able to reach these domains without signing in to Perseus. Saved grants will
        remain in place.
      </p>
      <strong>{selected.hosts.join(', ')}</strong>
      <div class="actions">
        <button class="danger" name="mode" value="allowed">Allow everyone</button><a
          href={path(item)}>Cancel</a
        >
      </div>
    </form>
  {:else if !isService && !selected.master && !selected.suspended && (task === 'suspend' || task === 'signout')}
    <form class="editor" method="post" action="/manage">
      {@render fields(task)}
      <h2>{task === 'suspend' ? 'Suspend operator?' : 'End all sessions?'}</h2>
      <p>
        All sessions will end. {task === 'suspend'
          ? 'Sign-in will be blocked until you restore the account. Grants will be preserved.'
          : 'The operator can sign in again with their password.'}
      </p>
      <div class="actions">
        <button class="danger"
          >{task === 'suspend' ? 'Suspend operator' : 'End all sessions'}</button
        ><a href={path(item)}>Cancel</a>
      </div>
    </form>
  {:else}
    {#if isService}
      <p>Service ID <strong>{selected.id}</strong></p>
      <section>
        <div class="bar">
          <h2>Domains</h2>
          <a href={path(item, 'domains')}>Add domains</a>
        </div>
        {#each selected.hosts as host (host)}<div class="line">{host}</div>{/each}
        <div class="line">
          {#if selected.mode === 'protected'}
            <span>Only operators with a grant can open this service.</span><a
              href={path(item, 'allow')}>Change to Allowed</a
            >
          {:else}
            <span
              >Anyone can open this service. Protecting it limits access to operators with grants.</span
            >
            <form method="post" action="/manage">
              {@render fields('policy')}<button name="mode" value="protected"
                >Protect service</button
              >
            </form>
          {/if}
        </div>
        <div class="line">
          <span>{selected.visible ? 'Listed in My apps' : 'Hidden from My apps'}</span><a
            href={path(item, 'listing')}>Edit listing</a
          >
        </div>
      </section>
    {:else}
      <section>
        <div class="bar">
          <h2>Account</h2>
          <span>{selected.sessions} active {selected.sessions === 1 ? 'session' : 'sessions'}</span>
        </div>
        {#if selected.master}
          <p>Master account. Protected services still require an explicit grant.</p>
        {:else if selected.suspended}
          <form method="post" action="/manage">
            {@render fields('resume')}
            <p>Restoring sign-in also restores access through saved grants.</p>
            <button>Restore operator</button>
          </form>
        {:else}
          <div class="actions">
            {#if selected.sessions}<a href={path(item, 'signout')}>End sessions</a>{/if}
            <a class="warn" href={path(item, 'suspend')}>Suspend operator</a>
          </div>
        {/if}
      </section>
    {/if}
    <section>
      <h2>{isService ? 'Operator grants' : 'Service grants'}</h2>
      <p>Grants apply only to Protected services.</p>
      {#each grants as grant (grant.email + ':' + grant.service)}
        {@const other = isService ? grant.email : grant.service}
        <form class="line" method="post" action="/manage">
          {@render fields('revoke')}
          <input type="hidden" name={isService ? 'email' : 'service'} value={other} />
          <span>{other}</span><button class="warn" aria-label={'Revoke access for ' + other}
            >Revoke</button
          >
        </form>
      {:else}
        <p>
          {isService && selected.mode === 'protected'
            ? 'No one can open this service yet. Grant access below, including for yourself.'
            : 'No grants yet.'}
        </p>
      {/each}
      {#if available.length && !selected.suspended}
        <form class="grant" method="post" action="/manage">
          {@render fields('grant')}
          <label
            >{isService ? 'Operator' : 'Service'}
            <select name={isService ? 'email' : 'service'} required>
              <option value="">Choose {isService ? 'an operator' : 'a service'}</option>
              {#each available as row (row.id)}<option value={isService ? row.email : row.id}
                  >{isService ? row.email : row.name + ' (' + row.id + ')'}</option
                >{/each}
            </select>
          </label>
          <button>Grant access</button>
        </form>
      {/if}
    </section>
  {/if}
{:else if item}
  <h1>{isService ? 'Service' : 'Operator'} unavailable</h1>
  <p>Return to the list to select another entry.</p>
{:else}
  <div class="bar">
    <h1>{isService ? 'Services' : 'Operators'}</h1>
    <a class="primary" href={path(null, 'new')}>{isService ? 'Register service' : 'Add operator'}</a
    >
  </div>
  <p>
    {isService
      ? 'Allowed services are open to everyone. Protected services require sign-in and a grant.'
      : 'Manage accounts, active sessions and service grants.'}
  </p>
  {#if rows.length}
    <input
      class="search"
      type="search"
      aria-label={isService ? 'Search services' : 'Search operators'}
      placeholder={isService ? 'Find a service or domain' : 'Find an email address'}
      bind:value={query}
    />
    <div class="directory">
      {#each matches as row (row.id)}
        {@const count = (isService ? byService[row.id] : byEmail[row.email])?.length ?? 0}
        <a class="entry" href={path(row.id)}>
          <div>
            <strong>{isService ? row.name : row.email}</strong>
            <small
              >{isService
                ? row.hosts.join(', ')
                : row.sessions +
                  (row.sessions === 1 ? ' active session' : ' active sessions')}</small
            >
          </div>
          <span class="count">{count} {count === 1 ? 'grant' : 'grants'}</span>
          {@render badge(row)}
          <svg aria-hidden="true" viewBox="0 0 20 20"><path d="m7 4 6 6-6 6" /></svg>
        </a>
      {:else}
        <p>No matches. Try another search.</p>
      {/each}
    </div>
  {:else}
    <p>Register your first service to manage its domains and access here.</p>
  {/if}
{/if}
