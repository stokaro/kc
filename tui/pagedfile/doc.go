// Package pagedfile reads a text file that is too large to hold in memory,
// one block at a time, so that a viewer can show any part of it without
// reading the rest.
//
// A Source reads the file by offset. FileSource is a local file; a program
// implements Source for other places, such as a file inside a container
// that takes one command per block.
//
// A Document is the cached view of one Source. It keeps at most
// Options.MaxBlocks blocks, the least recently used going first, finds
// line starts from any offset in either direction, and numbers the lines
// as far as blocks were read in order from the top. A Document does no
// I/O: Line, Prev and LineStartAt return their answer or the indexes of
// the blocks they need. The program reads those blocks where it likes,
// off its update loop, hands them to Put and asks again; it can show a
// placeholder meanwhile.
//
// A line ends after a newline. A run of Options.SplitBytes bytes without
// one is cut at the next multiple of SplitBytes, so one long line never
// needs the whole file, and the same line starts come out whichever way
// the file is read.
//
// Search streams over a Source for the next or the previous match of a
// MatchFunc and holds only a few blocks at a time. Scan counts the lines of
// a whole file, in the background for example, and Document.AdoptIndex
// takes the result. Both stop when their context is canceled.
//
// A Document is not safe for concurrent use; a Source may be read from
// several goroutines.
package pagedfile
