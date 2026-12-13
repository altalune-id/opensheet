import type { ComputedRef, InjectionKey } from "vue";

export interface PauseLabels {
  pauseLabel: string;
  playLabel: string;
}

export const pauseLabelsKey: InjectionKey<ComputedRef<PauseLabels>> = Symbol("pauseLabels");
