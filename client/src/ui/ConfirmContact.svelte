<script lang="ts">
  // 連絡先の確認を完了する画面(AUTH-51)。案内が無効であれば(AUTH-57)、完了を受け付けず、やめる操作だけを受け付ける。
  import type { App } from '../state/app';
  import type { ConfirmContactScreen } from '../state/screens';
  import type { Texts } from './texts/texts';

  let { app, screen, t }: { app: App; screen: ConfirmContactScreen; t: Texts } = $props();
</script>

<section class="panel stack" aria-labelledby="confirm-contact">
  <h1 id="confirm-contact">{t.confirmContactHeading}</h1>
  <!-- 連絡先が変わる利用者を、確かめられるように示す(AUTH-23)。新しい連絡先は、示さない。 -->
  <p>{t.confirmingContactOf(screen.me)}</p>
  <div class="actions">
    <button type="button" disabled={screen.busy || screen.invalid} onclick={() => app.confirmContactChange()}>
      {t.confirmContactChange}
    </button>
    <button type="button" disabled={screen.busy} onclick={() => app.cancelContactChange()}>{t.cancel}</button>
  </div>
  {#if screen.notice !== null}
    <p class="notice" role="alert">{t.notices[screen.notice]}</p>
  {/if}
</section>

<style>
  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
  }
</style>
