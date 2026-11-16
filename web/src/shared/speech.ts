export interface SpeechVoice {
  id: string;
  name: string;
  description: string;
  engine: 'ElevenLabs' | 'Kokoro' | 'OpenAI' | 'Local';
  language?: string;
  source?: 'elevenlabs' | 'openrouter' | 'openai' | 'local';
}

const localVoices = [
  { id: 'af_heart', name: 'Heart', description: 'Inglés (EE. UU.)', language: 'en-US' },
  { id: 'af_bella', name: 'Bella', description: 'Inglés (EE. UU.)', language: 'en-US' },
  { id: 'bf_emma', name: 'Emma', description: 'Inglés (GB)', language: 'en-GB' },
  { id: 'bm_george', name: 'George', description: 'Inglés (GB)', language: 'en-GB' },
  { id: 'pf_dora', name: 'Dora', description: 'Portugués (Brasil)', language: 'pt-BR' },
  { id: 'pm_alex', name: 'Alex', description: 'Portugués (Brasil)', language: 'pt-BR' },
  { id: 'ef_dora', name: 'Dora', description: 'Español', language: 'es' },
  { id: 'em_alex', name: 'Alex', description: 'Español', language: 'es' },
  { id: 'ff_siwis', name: 'Siwis', description: 'Francés', language: 'fr-FR' },
  { id: 'hf_alpha', name: 'Alpha', description: 'Hindi', language: 'hi-IN' },
  { id: 'hm_omega', name: 'Omega', description: 'Hindi', language: 'hi-IN' },
  { id: 'if_sara', name: 'Sara', description: 'Italiano', language: 'it-IT' },
  { id: 'im_nicola', name: 'Nicola', description: 'Italiano', language: 'it-IT' },
] as const;

const builtInSpeechVoices = [
  ...localVoices.map((voice) => ({
    ...voice,
    id: `local:${voice.id}` as const,
    engine: 'Local' as const,
  })),
  {
    id: 'elevenlabs:sarah',
    name: 'Sarah',
    description: 'Cálida y natural',
    engine: 'ElevenLabs',
  },
  {
    id: 'elevenlabs:brian',
    name: 'Brian',
    description: 'Profunda y tranquilizadora',
    engine: 'ElevenLabs',
  },
  {
    id: 'elevenlabs:alice',
    name: 'Alice',
    description: 'Clara y atractiva',
    engine: 'ElevenLabs',
  },
  {
    id: 'elevenlabs:george',
    name: 'George',
    description: 'Cálida y expresiva',
    engine: 'ElevenLabs',
  },
  ...localVoices.map((voice) => ({
    ...voice,
    id: `kokoro:${voice.id}` as const,
    engine: 'Kokoro' as const,
  })),
  {
    id: 'kokoro:jf_alpha',
    name: 'Alpha',
    description: 'Japonés',
    engine: 'Kokoro',
    language: 'ja-JP',
  },
  {
    id: 'kokoro:jm_kumo',
    name: 'Kumo',
    description: 'Japonés',
    engine: 'Kokoro',
    language: 'ja-JP',
  },
  {
    id: 'kokoro:zf_xiaobei',
    name: 'Xiaobei',
    description: 'Chino mandarín',
    engine: 'Kokoro',
    language: 'zh-CN',
  },
  {
    id: 'kokoro:zm_yunxi',
    name: 'Yunxi',
    description: 'Chino mandarín',
    engine: 'Kokoro',
    language: 'zh-CN',
  },
  { id: 'openai:coral', name: 'Coral', description: 'Cálida y amable', engine: 'OpenAI' },
  { id: 'openai:marin', name: 'Marin', description: 'Clara y natural', engine: 'OpenAI' },
  { id: 'openai:cedar', name: 'Cedar', description: 'Tranquila y serena', engine: 'OpenAI' },
  { id: 'openai:sage', name: 'Sage', description: 'Suave y reflexiva', engine: 'OpenAI' },
  { id: 'openai:alloy', name: 'Alloy', description: 'Multilingüe', engine: 'OpenAI' },
  { id: 'openai:ash', name: 'Ash', description: 'Multilingüe', engine: 'OpenAI' },
  { id: 'openai:ballad', name: 'Ballad', description: 'Multilingüe', engine: 'OpenAI' },
  { id: 'openai:echo', name: 'Echo', description: 'Multilingüe', engine: 'OpenAI' },
  { id: 'openai:fable', name: 'Fable', description: 'Multilingüe', engine: 'OpenAI' },
  { id: 'openai:nova', name: 'Nova', description: 'Multilingüe', engine: 'OpenAI' },
  { id: 'openai:onyx', name: 'Onyx', description: 'Multilingüe', engine: 'OpenAI' },
  { id: 'openai:shimmer', name: 'Shimmer', description: 'Multilingüe', engine: 'OpenAI' },
  { id: 'openai:verse', name: 'Verse', description: 'Multilingüe', engine: 'OpenAI' },
] as const satisfies readonly SpeechVoice[];

export const speechVoices = builtInSpeechVoices.map(
  (voice) =>
    ({
      ...voice,
      source:
        voice.engine === 'Local' ? 'local' : voice.engine === 'OpenAI' ? 'openai' : 'openrouter',
    }) satisfies SpeechVoice,
);

export function isSpeechVoiceId(id: string) {
  return (
    speechVoices.some((voice) => voice.id === id) ||
    /^elevenlabs-direct:[A-Za-z0-9_-]{1,64}$/.test(id)
  );
}
