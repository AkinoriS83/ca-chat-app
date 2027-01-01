<script lang="ts">
  // ログインしている利用者(AUTH-23)、ログアウト(AUTH-25)、プロフィール、連絡先、秘密の編集。
  import type { App } from '../../state/app';
  import type { HomeScreen } from '../../state/screens';
  import type { Texts } from '../texts/texts';
  import { watch } from '../watch.svelte';
  import ContactChangeForm from './ContactChangeForm.svelte';
  import ProfileForm from './ProfileForm.svelte';
  import SecretChangeForm from './SecretChangeForm.svelte';

  let { app, screen, t }: { app: App; screen: HomeScreen; t: Texts } = $props();

  let account = $derived(screen.account);
  const watched = watch(() => account.getState(), (listener) => account.subscribe(listener));
  let forms = $derived(watched.current);
</script>

{#if screen.contactChanged}
  <p role="status">{t.contactChanged}</p>
{/if}
<p class="me">{t.loggedInAs(screen.me)}</p>
<button type="button" disabled={screen.loggingOut} onclick={() => app.logout()}>{t.logout}</button>
{#if screen.notice !== null}
  <p class="notice" role="alert">{t.notices[screen.notice]}</p>
{/if}

<ProfileForm {account} form={forms.profile} {t} />
<ContactChangeForm {account} form={forms.contactChange} {t} />
<SecretChangeForm {account} form={forms.secretChange} {t} />

<style>
  .me {
    font-weight: bold;
  }
</style>
