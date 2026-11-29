import { create } from 'zustand'

/** App-wide dialog state, so the command palette can open dialogs owned elsewhere. */
type UiState = {
  creating: 'portfolio' | 'watchlist' | null
  importOpen: boolean
  paletteOpen: boolean
  setCreating: (c: UiState['creating']) => void
  setImportOpen: (o: boolean) => void
  setPaletteOpen: (o: boolean) => void
}

export const useUi = create<UiState>((set) => ({
  creating: null,
  importOpen: false,
  paletteOpen: false,
  setCreating: (creating) => set({ creating }),
  setImportOpen: (importOpen) => set({ importOpen }),
  setPaletteOpen: (paletteOpen) => set({ paletteOpen }),
}))
