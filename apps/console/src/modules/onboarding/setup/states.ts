import type { HubState } from "./model";
import type { CopyKey } from "./screen-copy";

export const stateKey = (state: HubState): CopyKey => `state.${state}`;
export const nextKey = (state: HubState): CopyKey => `next.${state}`;
