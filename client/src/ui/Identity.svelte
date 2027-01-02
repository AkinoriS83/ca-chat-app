<script lang="ts">
  // 利用者を示す表記。表示名を目立たせ、識別名に「@」を付けて添える。識別名を示されなかった相手(CNV-08、BLK-10)には、表示名だけを
  // 示す。文字として示す機能(テキストの式)だけで示す(AUTH-27)。
  import type { Partner } from '../state/types';

  let { profile }: { profile: Partner } = $props();
</script>

<span class="identity"><span class="name">{profile.displayName}</span> {#if profile.handle !== null}<span class="muted">@{profile.handle}</span>{/if}</span>

<style>
  .identity {
    overflow-wrap: anywhere;
  }

  .name {
    font-weight: bold;
  }
</style>
