<script lang="ts">
  // 相手のプレゼンスの表示(PRES-05)。色だけに拠らず、印の形と、文言で、見分けられるように示す。
  // 得ていない相手には、オンラインとも、オフラインとも、示さない。
  import type { ShownPresence } from '../../state/presence';
  import type { Texts } from '../texts/texts';

  let { presence, t }: { presence: ShownPresence; t: Texts } = $props();
</script>

{#if presence !== null}
  <span class="presence muted">
    <span class={['mark', presence]} aria-hidden="true"></span>
    {t.presence[presence]}
  </span>
{/if}

<style>
  .presence {
    white-space: nowrap;
  }

  /* 印。オフラインは、輪、オンラインは、枠線を太くして、塗った丸にする。地の色を使わないのは、配色を強制する設定でも、
     形が残るためである。 */
  .mark {
    display: inline-block;
    width: 0.625rem;
    height: 0.625rem;
    border: 0.125rem solid currentColor;
    border-radius: 50%;
  }

  .mark.online {
    border-width: 0.3125rem;
  }
</style>
