export function formatJobError(message: string): string {
  if (message.includes('no scene changes detected')) {
    return '场景切换采样未检测到超过当前阈值的画面变化。请降低场景阈值，或改用均匀/固定间隔/关键帧采样。';
  }
  if (message.includes('no keyframes found')) {
    return '未找到可用关键帧，请改用其他采样方式。';
  }
  return message;
}
