<script lang="ts">
  // 利用者を示す表記。表示名を目立たせ、識別名に「@」を付けて添える。文字として示す機能(テキストの式)だけで示す(AUTH-27)。
  import type { Profile } from '../state/types';

  let { profile }: { profile: Profile } = $props();
</script>

<span class="identity"><span class="name">{profile.displayName}</span> <span class="handle">@{profile.handle}</span></span>

<style>
  .identity {
    overflow-wrap: anywhere;
  }

  .name {
    font-weight: bold;
  }

  .handle {
    font-size: 0.875rem;
  }
</style>
