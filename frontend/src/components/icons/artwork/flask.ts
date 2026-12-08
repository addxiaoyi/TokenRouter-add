// Artwork adapted from Lucide; rocking animation adapted from Lucide Animated.
// See ../README.md for the licenses and pinned versions.
// https://github.com/lucide-icons/lucide/blob/66d8f9fc394b8530377e5f6112f0b8908ba01280/icons/flask-conical.svg
// https://github.com/pqoqubbw/icons/blob/072c38b1b04ea738d90a084485ccaad4b890ddca/icons/flask.tsx
import { h } from 'vue'
import { motion } from 'motion-v'
import type { IconDefinition } from '../types'

// flask.ts renders a conical flask inside the shared 24-unit icon viewport.
// Its outline, liquid surface, and neck share one animated group so navigation
// links inherit the wrapper's stroke weight, color, sizing, and interaction
// controls.

// icon binds the flask artwork and rocking feedback to the shared animation controller.
const icon: IconDefinition = {
  name: 'flask',
  normal: 'normal',
  animate: ['animate'],
  render: (controls) =>
    h(
      motion.g,
      {
        animate: controls,
        variants: {
          normal: { rotate: 0, scale: 1 },
          animate: {
            scale: 0.9,
            rotate: [0, 6, -6, 3, -3, 0],
            transition: {
              duration: 0.8,
              scale: {
                duration: 0.3,
                type: 'spring',
                bounce: 0.4,
                stiffness: 150,
                damping: 10,
              },
            },
          },
        },
        initial: 'normal',
      },
      () => [
        h('path', {
          d: 'M14 2v6a2 2 0 0 0 .245.96l5.51 10.08A2 2 0 0 1 18 22H6a2 2 0 0 1-1.755-2.96l5.51-10.08A2 2 0 0 0 10 8V2',
        }),
        h('path', { d: 'M6.453 15h11.094' }),
        h('path', { d: 'M8.5 2h7' }),
      ],
    ),
}

export default icon
