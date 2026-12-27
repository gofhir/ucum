//go:build race

package engine

// raceEnabled es true con -race: sus sync.Pool botan entradas al azar, así que
// lo que se asigna no es fijo y ningún presupuesto de bytes sirve. Se comprueba
// el valor, y los presupuestos se miden sin -race, en make sweep.
const raceEnabled = true
