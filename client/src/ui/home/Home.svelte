<script lang="ts">
  // ログイン済みの画面(AUTH-23)。ログインしている利用者、プロフィールの編集、連絡先の変更の申し込み、
  // 秘密の変更、会話の一覧、相手の特定、開いている会話からなる。現在の連絡先は、示さない(AUTH-49)。
  import { untrack } from 'svelte';

  import type { App, HomeScreen } from '../../state/app';
  import type { FieldReason } from '../../state/types';
  import Conversation from './Conversation.svelte';
  import ConversationList from './ConversationList.svelte';
  import type { Texts } from '../texts/texts';

  let { app, screen, t }: { app: App; screen: HomeScreen; t: Texts } = $props();

  let chat = $derived(screen.chat);
  let view = $state.raw(untrack(() => screen.chat.getState()));
  $effect(() => {
    view = chat.getState();
    return chat.subscribe((next) => {
      view = next;
    });
  });

  function submit(event: SubmitEvent): void {
    event.preventDefault();
    chat.find();
  }

  let account = $derived(screen.account);
  let forms = $state.raw(untrack(() => screen.account.getState()));
  $effect(() => {
    forms = account.getState();
    return account.subscribe((next) => {
      forms = next;
    });
  });

  let change = $derived(forms.secretChange);
  function submitChange(event: SubmitEvent): void {
    event.preventDefault();
    account.changeSecret();
  }

  let profile = $derived(forms.profile);
  function submitProfile(event: SubmitEvent): void {
    event.preventDefault();
    account.editProfile();
  }

  let contactChange = $derived(forms.contactChange);
  function submitContactChange(event: SubmitEvent): void {
    event.preventDefault();
    account.applyContactChange();
  }
</script>

{#snippet reasonOf(id: string, reason: FieldReason | undefined)}
  {#if reason !== undefined}
    <p {id} class="notice" role="alert">{t.fieldReasons[reason]}</p>
  {/if}
{/snippet}

{#if screen.contactChanged}
  <p role="status">{t.contactChanged}</p>
{/if}
<p class="me">{t.loggedInAs(screen.me)}</p>
<button type="button" disabled={screen.loggingOut} onclick={() => app.logout()}>{t.logout}</button>
{#if screen.notice !== null}
  <p class="notice" role="alert">{t.notices[screen.notice]}</p>
{/if}

<!-- プロフィールの編集(AUTH-43)。書き換えられていない間は、送信を受け付けない。 -->
<section aria-labelledby="profile">
  <h2 id="profile">{t.profileHeading}</h2>
  <form class="fields" onsubmit={submitProfile}>
    <label>
      {t.newHandle}
      <input
        type="text"
        autocomplete="off"
        autocapitalize="off"
        spellcheck="false"
        value={profile.handle}
        readonly={profile.busy}
        aria-invalid={profile.errors.handle !== undefined}
        aria-describedby="profile-handle-reason"
        oninput={(event) => account.setProfile({ handle: event.currentTarget.value })}
      />
    </label>
    {@render reasonOf('profile-handle-reason', profile.errors.handle)}
    <label>
      {t.newDisplayName}
      <input
        type="text"
        autocomplete="off"
        value={profile.displayName}
        readonly={profile.busy}
        aria-invalid={profile.errors.displayName !== undefined}
        aria-describedby="profile-display-name-reason"
        oninput={(event) => account.setProfile({ displayName: event.currentTarget.value })}
      />
    </label>
    {@render reasonOf('profile-display-name-reason', profile.errors.displayName)}
    <button type="submit" disabled={profile.busy || !profile.edited}>{t.editProfile}</button>
    {#if profile.changed}
      <p role="status">{t.profileChanged}</p>
    {/if}
    {#if profile.notice !== null}
      <p class="notice" role="alert">{t.notices[profile.notice]}</p>
    {/if}
  </form>
</section>

<!-- 連絡先の変更の申し込み(AUTH-49)。 -->
<section aria-labelledby="contact-change">
  <h2 id="contact-change">{t.contactChangeHeading}</h2>
  <form class="fields" onsubmit={submitContactChange}>
    <label>
      {t.newContact}
      <input
        type="text"
        inputmode="email"
        autocomplete="email"
        autocapitalize="off"
        spellcheck="false"
        value={contactChange.contact}
        readonly={contactChange.busy}
        oninput={(event) => account.setContactChange({ contact: event.currentTarget.value })}
      />
    </label>
    <label>
      {t.currentSecret}
      <input
        type="password"
        autocomplete="current-password"
        value={contactChange.current}
        readonly={contactChange.busy}
        oninput={(event) => account.setContactChange({ current: event.currentTarget.value })}
      />
    </label>
    <button type="submit" disabled={contactChange.busy}>{t.applyContactChange}</button>
    {#if contactChange.accepted}
      <p role="status">{t.contactChangeAccepted}</p>
    {/if}
    {#if contactChange.notice !== null}
      <p class="notice" role="alert">{t.notices[contactChange.notice]}</p>
    {/if}
  </form>
</section>

<!-- 秘密の変更(AUTH-36)。 -->
<section aria-labelledby="change">
  <h2 id="change">{t.changeHeading}</h2>
  <form class="fields" onsubmit={submitChange}>
    <label>
      {t.currentSecret}
      <input
        type="password"
        autocomplete="current-password"
        value={change.current}
        readonly={change.busy}
        oninput={(event) => account.setSecretChange({ current: event.currentTarget.value })}
      />
    </label>
    <label>
      {t.replacementSecret}
      <input
        type="password"
        autocomplete="new-password"
        value={change.next}
        readonly={change.busy}
        oninput={(event) => account.setSecretChange({ next: event.currentTarget.value })}
      />
    </label>
    <button type="submit" disabled={change.busy}>{t.changeSecret}</button>
    {#if change.changed}
      <p role="status">{t.secretChanged}</p>
    {/if}
    {#if change.notice !== null}
      <p class="notice" role="alert">{t.notices[change.notice]}</p>
    {/if}
  </form>
</section>

<ConversationList {chat} list={view.list} {t} />

<!-- 相手の特定(CNV-01)。 -->
<form class="fields find" onsubmit={submit}>
  <label>
    {t.partnerHandle}
    <input
      type="text"
      autocomplete="off"
      autocapitalize="off"
      spellcheck="false"
      value={view.handle}
      oninput={(event) => chat.setHandle(event.currentTarget.value)}
    />
  </label>
  <button type="submit" disabled={view.finding}>{t.find}</button>
  {#if view.findNotice !== null}
    <p class="notice" role="alert">{t.notices[view.findNotice]}</p>
  {/if}
</form>
{#if view.partner !== null}
  <p class="partner">{t.identity(view.partner)}</p>
  <button type="button" onclick={() => chat.openConversation()}>{t.openConversation}</button>
{/if}

{#if view.conversation !== null}
  <Conversation {chat} conversation={view.conversation} me={screen.me} {t} />
{/if}

<style>
  .me {
    font-weight: bold;
  }

  .find {
    margin-top: 1rem;
  }

  .partner {
    overflow-wrap: anywhere;
  }
</style>
