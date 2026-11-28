//! Deterministic keyed PRNG for surrogate generation.
//!
//! `persona_value = Gen(type, HMAC(key, canonical(value)))` (build prompt
//! §6.2). Every random choice in generation is drawn from an HMAC-SHA256
//! counter stream seeded by that HMAC, so the same (key, type, value)
//! always yields the same surrogate, and nothing here needs an OS RNG
//! (keeps the core wasm32-clean).

use hmac::{Hmac, Mac};
use sha2::Sha256;

type HmacSha256 = Hmac<Sha256>;

/// HMAC-SHA256 helper.
pub fn hmac(key: &[u8], parts: &[&[u8]]) -> [u8; 32] {
    let mut mac = HmacSha256::new_from_slice(key).expect("hmac accepts any key length");
    for p in parts {
        mac.update(p);
        mac.update(b"\x1f"); // unit separator: no ambiguity between parts
    }
    mac.finalize().into_bytes().into()
}

/// Counter-mode PRNG over HMAC-SHA256.
pub struct Prng {
    seed: [u8; 32],
    counter: u64,
    buf: [u8; 32],
    pos: usize,
}

impl Prng {
    /// Seed from a key and a label set (type, canonical value, attempt).
    pub fn new(key: &[u8], label: &[&[u8]]) -> Self {
        Self {
            seed: hmac(key, label),
            counter: 0,
            buf: [0; 32],
            pos: 32,
        }
    }

    /// Seed from raw bytes (already an HMAC output).
    pub fn from_seed(seed: [u8; 32]) -> Self {
        Self {
            seed,
            counter: 0,
            buf: [0; 32],
            pos: 32,
        }
    }

    fn refill(&mut self) {
        self.buf = hmac(&self.seed, &[&self.counter.to_be_bytes()]);
        self.counter += 1;
        self.pos = 0;
    }

    pub fn next_u8(&mut self) -> u8 {
        if self.pos >= 32 {
            self.refill();
        }
        let b = self.buf[self.pos];
        self.pos += 1;
        b
    }

    pub fn next_u32(&mut self) -> u32 {
        u32::from_be_bytes([
            self.next_u8(),
            self.next_u8(),
            self.next_u8(),
            self.next_u8(),
        ])
    }

    pub fn next_u64(&mut self) -> u64 {
        ((self.next_u32() as u64) << 32) | self.next_u32() as u64
    }

    /// Uniform in `0..n` (rejection sampling; n must be > 0).
    pub fn below(&mut self, n: u32) -> u32 {
        assert!(n > 0);
        let zone = u32::MAX - (u32::MAX % n);
        loop {
            let v = self.next_u32();
            if v < zone {
                return v % n;
            }
        }
    }

    /// Uniform in `lo..=hi`.
    pub fn range_inclusive(&mut self, lo: i64, hi: i64) -> i64 {
        debug_assert!(hi >= lo);
        lo + self.below((hi - lo + 1) as u32) as i64
    }

    pub fn pick<'a, T>(&mut self, xs: &'a [T]) -> &'a T {
        &xs[self.below(xs.len() as u32) as usize]
    }

    pub fn digits(&mut self, n: usize) -> String {
        (0..n)
            .map(|_| char::from(b'0' + self.below(10) as u8))
            .collect()
    }

    pub fn upper_letters(&mut self, n: usize) -> String {
        (0..n)
            .map(|_| char::from(b'A' + self.below(26) as u8))
            .collect()
    }

    pub fn hex(&mut self, n: usize) -> String {
        const H: &[u8] = b"0123456789abcdef";
        (0..n)
            .map(|_| char::from(H[self.below(16) as usize]))
            .collect()
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn deterministic_and_key_separated() {
        let mut a = Prng::new(b"k1", &[b"name", b"alice"]);
        let mut b = Prng::new(b"k1", &[b"name", b"alice"]);
        let mut c = Prng::new(b"k2", &[b"name", b"alice"]);
        let mut d = Prng::new(b"k1", &[b"name", b"alic", b"e"]);
        let (x, y, z, w) = (a.next_u64(), b.next_u64(), c.next_u64(), d.next_u64());
        assert_eq!(x, y);
        assert_ne!(x, z);
        assert_ne!(x, w, "part separator must prevent concatenation ambiguity");
    }

    #[test]
    fn below_is_in_range() {
        let mut p = Prng::new(b"k", &[b"x"]);
        for _ in 0..10_000 {
            assert!(p.below(7) < 7);
        }
    }
}
