<script lang="ts">
  // 入力、1つ分。名前、入力の条件、正しくない理由を示し、条件と理由を、入力に関連付けて、読み上げられるようにする。
  import type { HTMLInputAttributes } from 'svelte/elements';

  interface Props extends Omit<HTMLInputAttributes, 'id' | 'type' | 'value' | 'oninput'> {
    label: string;
    // contact は、連絡先、handle は、識別名である。どちらも、大文字への置き換えと、綴りの確認を、ブラウザにさせない。
    kind?: 'text' | 'contact' | 'handle' | 'secret';
    value: string;
    // rule は、入力の条件。
    rule?: string;
    // error は、正しくない理由。
    error?: string | undefined;
    oninput: (value: string) => void;
  }

  let { label, kind = 'text', value, rule, error, oninput, ...rest }: Props = $props();

  const id = $props.id();
  let describedBy = $derived(
    [rule === undefined ? [] : [`${id}-rule`], error === undefined ? [] : [`${id}-error`]].flat().join(' '),
  );
  let verbatim = $derived(kind === 'contact' || kind === 'handle');
</script>

<!-- 連絡先の入力も、文字の入力とする。ブラウザの検証に、止めさせないためである。正は、サーバーである。 -->
<div class="field">
  <label for={id}>{label}</label>
  <input
    {...rest}
    {id}
    type={kind === 'secret' ? 'password' : 'text'}
    inputmode={kind === 'contact' ? 'email' : undefined}
    autocapitalize={verbatim ? 'off' : undefined}
    spellcheck={verbatim ? 'false' : undefined}
    {value}
    aria-invalid={error !== undefined}
    aria-describedby={describedBy === '' ? undefined : describedBy}
    oninput={(event) => oninput(event.currentTarget.value)}
  />
  {#if rule !== undefined}
    <p id={`${id}-rule`} class="rule">{rule}</p>
  {/if}
  {#if error !== undefined}
    <p id={`${id}-error`} class="notice" role="alert">{error}</p>
  {/if}
</div>

<style>
  .field {
    display: grid;
    gap: 0.25rem;
  }

  p {
    margin: 0;
  }

  .rule {
    font-size: 0.875rem;
  }
</style>
