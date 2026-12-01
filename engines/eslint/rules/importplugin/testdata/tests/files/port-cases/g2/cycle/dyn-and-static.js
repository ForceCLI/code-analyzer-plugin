import { foo } from '../../../cycles/depth-zero';
export const later = () => import('../../../cycles/depth-zero');
export { foo };
