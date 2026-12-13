import { create } from 'zustand';

type PlayerState = {
  isPlaying: boolean;
  currentTime: number;
  duration: number;
  setIsPlaying: (value: boolean) => void;
  setCurrentTime: (value: number) => void;
  setDuration: (value: number) => void;
  reset: () => void;
};

export const usePlayerStore = create<PlayerState>((set) => ({
  isPlaying: false,
  currentTime: 0,
  duration: 0,
  setIsPlaying: (value) => set({ isPlaying: value }),
  setCurrentTime: (value) => set({ currentTime: value }),
  setDuration: (value) => set({ duration: value }),
  reset: () => set({ isPlaying: false, currentTime: 0, duration: 0 }),
}));
