# Type checks the haskell backend's module with every warning an error.
{ smokeCheck, ghc }:
smokeCheck "haskell" [ ghc ] "ghc -fno-code -Wall -Werror out/*.hs"
