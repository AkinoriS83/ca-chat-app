<script lang="ts">
  // ログイン済みの画面(AUTH-23)。部分の配置だけを持つ。
  import type { App } from '../../state/app';
  import type { HomeScreen } from '../../state/screens';
  import type { Texts } from '../texts/texts';
  import { watch } from '../watch.svelte';
  import Account from './Account.svelte';
  import Conversation from './Conversation.svelte';
  import ConversationList from './ConversationList.svelte';
  import FindForm from './FindForm.svelte';

  let { app, screen, t }: { app: App; screen: HomeScreen; t: Texts } = $props();

  let chat = $derived(screen.chat);
  const watched = watch(() => chat.getState(), (listener) => chat.subscribe(listener));
  let view = $derived(watched.current);
</script>

<Account {app} {screen} {t} />
<FindForm {chat} {view} {t} />
<ConversationList {chat} list={view.list} openId={view.conversation?.conversationId ?? null} {t} />
{#if view.conversation !== null}
  <!-- 会話を開くたびに、作り直す。同じ会話を開き直した場合も、最新のメッセージを見せるためである。 -->
  {#key view.conversation.generation}
    <Conversation {chat} conversation={view.conversation} me={screen.me} {t} />
  {/key}
{/if}
