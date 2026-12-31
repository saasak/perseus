<script>
  import { startAuthentication, startRegistration } from '@simplewebauthn/browser';
  let { keys } = $props();
  let busy = $state(false);
  let message = $state('');

  async function post(action, fields = {}) {
    const result = await fetch('/passkey', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ action, ...fields }),
    });
    if (!result.ok) throw new Error();
    return result.json();
  }

  async function run(id) {
    if (busy) return;
    busy = true;
    message = '';
    try {
      if (id) {
        if (!confirm('Remove this passkey and sign out other sessions?')) return;
        await post('remove', { id });
      } else if (keys) {
        const response = await startRegistration({ optionsJSON: await post('register') });
        await post('enroll', { response });
      } else {
        const response = await startAuthentication({ optionsJSON: await post('login') });
        await post('authenticate', { response });
      }
      location.reload();
    } catch {
      message = keys ? 'Passkey change cancelled or failed. Try signing in again.' : 'Passkey sign-in cancelled or failed. Try again or use your password.';
    } finally {
      busy = false;
    }
  }
</script>

{#if keys}
  <h2>Passkeys</h2>
  {#each keys as key (key.id)}
    <p>Added {new Date(key.createdAt).toISOString().slice(0, 10)} · …{key.id.slice(-5)}
      <button class="warn" disabled={busy} onclick={() => run(key.id)}>Remove</button>
    </p>
  {/each}
{/if}
<button class="quiet" disabled={busy} onclick={() => run()}>{keys ? 'Add passkey' : 'Sign in with a passkey'}</button>
{#if message}<p role="alert">{message}</p>{/if}
