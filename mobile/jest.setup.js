/* global jest */
/**
 * Jest native-module mocks. Responsibility: in-memory AsyncStorage and
 * SecureStore so lib tests never touch a native module (§2.1).
 * Must never: be imported by production code, or fake server behaviour.
 */
jest.mock("@react-native-async-storage/async-storage", () => {
  const store = new Map();
  return {
    __esModule: true,
    default: {
      getItem: async (k) => (store.has(k) ? store.get(k) : null),
      setItem: async (k, v) => store.set(k, v),
      removeItem: async (k) => store.delete(k),
      clear: async () => store.clear(),
    },
  };
});

jest.mock("expo-secure-store", () => {
  const store = new Map();
  return {
    getItemAsync: async (k) => (store.has(k) ? store.get(k) : null),
    setItemAsync: async (k, v) => store.set(k, v),
    deleteItemAsync: async (k) => store.delete(k),
  };
});

// The evidence component starts a player only when a test supplies audio.
jest.mock("expo-audio", () => ({
  useAudioPlayer: jest.fn(),
  useAudioPlayerStatus: jest.fn(),
}));
