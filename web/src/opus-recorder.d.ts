declare module 'opus-recorder' {
  export interface RecorderConfig {
    encoderPath?: string;
    numberOfChannels?: number;
    encoderSampleRate?: number;
    encoderApplication?: number;
    encoderBitRate?: number;
    encoderComplexity?: number;
    streamPages?: boolean;
    mediaTrackConstraints?: MediaTrackConstraints | boolean;
    recordingGain?: number;
    monitorGain?: number;
  }

  export default class Recorder {
    constructor(config?: RecorderConfig);
    static isRecordingSupported(): boolean;
    ondataavailable: ((datos: ArrayBuffer) => void) | null;
    onstop: (() => void) | null;
    onstart: (() => void) | null;
    start(): Promise<void>;
    stop(): void;
    close(): Promise<void>;
  }
}

declare module 'opus-recorder/dist/encoderWorker.min.js?url' {
  const url: string;
  export default url;
}
