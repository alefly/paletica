using System.Windows;
using System.Windows.Media;
namespace PaleticaStudio.Core;

public static class Vectorizer
{
    sealed class Chain
    {
        public int[] Vertices=[];
        public List<Vec> Points=[];
    }
    readonly record struct EdgeInfo(int Chain,int Origin);
    readonly record struct Directed(int Chain,bool Forward,int Start,int End,int StartDirection,int EndDirection);
    static long EdgeKey(int a,int b)=>((long)Math.Min(a,b)<<32)|(uint)Math.Max(a,b);
    static int Direction(int a,int b,int stride)=>(b-a) switch{1=>0,var d when d==stride=>1,-1=>2,_=>3};
    static int Priority(int next,int previous)=>((next-previous+4)%4) switch{1=>0,0=>1,3=>2,_=>3};
    static string F(double v)=>v.ToString("0.###",CultureInfo.InvariantCulture);

    public static void Rebuild(Draft draft,EditorOptions options,CancellationToken token)
    {
        int n=draft.Side;
        draft.Warnings.Clear();
        if(n<3||draft.Labels.Length!=n*n||draft.Palette.Count<1||draft.Palette.Count>50||draft.Labels.Any(v=>v>=draft.Palette.Count))throw new FormatException("Неверная карта цветов проекта.");
        if(draft.SourceLabs.Length!=n*n)throw new FormatException("Не совпадает размер исходника и схемы.");
        int bins=Math.Clamp((254-draft.Overrides.Count)/Math.Max(1,draft.Palette.Count*3),1,12);
        if(draft.Palette.Count*bins*3+draft.Overrides.Count>254)throw new InvalidOperationException("Слишком много ручных областей. Уберите часть выделенных участков или уменьшите число цветов.");
        var (patches,patchIds)=Analyzer.Components(draft.Labels.Select(v=>(int)v).ToArray(),n,token);draft.Patches=patches;draft.PatchIds=patchIds;
        var colourDepth=DepthMap(draft.Labels.Select(v=>(int)v).ToArray(),n,token);
        foreach(var patch in patches){patch.Depth=patch.Pixels.Max(p=>colourDepth[p]);patch.Anchor=patch.Pixels.MaxBy(p=>colourDepth[p]);}
        // Width grows smoothly with physical thickness instead of saturating early.
        var widths=patches.Select(p=>Math.Clamp(1.8*Math.Pow(Math.Min(Math.Max(1,2*p.Depth)*1000.0/n,Math.Sqrt(p.Pixels.Length)*1000.0/n),.7),2,96)).ToArray();
        var widthClasses=new int[patches.Count];var widthTargets=new double[draft.Palette.Count,3];
        for(int c=0;c<draft.Palette.Count;c++)
        {
            var ids=Enumerable.Range(0,patches.Count).Where(i=>patches[i].Colour==c).ToArray();if(ids.Length==0)continue;
            var centres=new List<double>{Math.Log(ids.Min(i=>widths[i]))};
            while(centres.Count<3)
            {
                int far=ids.MaxBy(i=>centres.Min(v=>Math.Abs(v-Math.Log(widths[i]))));double value=Math.Log(widths[far]);
                if(centres.Min(v=>Math.Abs(v-value))<Math.Log(1.15))break;centres.Add(value);
            }
            for(int pass=0;pass<12;pass++)
            {
                var widthSums=new double[centres.Count];var weights=new double[centres.Count];
                foreach(int id in ids){double value=Math.Log(widths[id]),weight=Math.Sqrt(patches[id].Pixels.Length);int bucket=Enumerable.Range(0,centres.Count).MinBy(i=>Math.Abs(centres[i]-value));widthSums[bucket]+=value*weight;weights[bucket]+=weight;}
                for(int i=0;i<centres.Count;i++)if(weights[i]>0)centres[i]=widthSums[i]/weights[i];
            }
            centres.Sort();for(int i=0;i<centres.Count;i++)widthTargets[c,i]=Math.Round(Math.Exp(centres[i]),2);
            foreach(int id in ids)widthClasses[id]=Enumerable.Range(0,centres.Count).MinBy(i=>Math.Abs(centres[i]-Math.Log(widths[id])));
        }
        var field=options.AutoDirection?new DirectionField(draft.SourceLabs,n,token):null;
        var keys=new int[n*n];
        for(int y=0;y<n;y++)
        {
            token.ThrowIfCancellationRequested();for(int x=0;x<n;x++)
            {
                int p=y*n+x;double angle=field?.At((x+.5)/n,(y+.5)/n)??0;
                int bin=(int)Math.Round(angle*bins/180)%bins;keys[p]=(draft.Labels[p]*bins+bin)*3+widthClasses[patchIds[p]];
            }
        }
        var occupied=new HashSet<int>();
        for(int i=0;i<draft.Overrides.Count;i++)
        {
            var ov=draft.Overrides[i];if(ov.Pixels.Length==0||!double.IsFinite(ov.Angle)||!double.IsFinite(ov.Width)||ov.Width<=0)throw new FormatException("Неверные ручные настройки кисти.");
            byte? colour=null;
            foreach(int p in ov.Pixels)
            {
                if(p<0||p>=keys.Length||!occupied.Add(p))throw new FormatException("Ручные области пересекаются или выходят за кадр.");
                colour??=draft.Labels[p];if(colour!=draft.Labels[p])throw new FormatException("Ручной участок должен иметь один цвет.");keys[p]=100000+i;
            }
        }
        var depth=DepthMap(keys,n,token);
        foreach(var p in patches)p.Anchor=p.Pixels.MaxBy(v=>depth[v]);
        var groupPixels=new SortedDictionary<int,List<int>>();
        for(int p=0;p<keys.Length;p++){if(!groupPixels.TryGetValue(keys[p],out var list))groupPixels[keys[p]]=list=[];list.Add(p);}

        int stride=n+1;
        var adjacency=new Dictionary<int,List<int>>();var regionEdges=new Dictionary<int,List<(int A,int B)>>();
        void Add(int group,int a,int b)
        {
            if(!regionEdges.TryGetValue(group,out var edges))regionEdges[group]=edges=[];edges.Add((a,b));
            if(!adjacency.TryGetValue(a,out var aa))adjacency[a]=aa=[];if(!aa.Contains(b))aa.Add(b);
            if(!adjacency.TryGetValue(b,out var bb))adjacency[b]=bb=[];if(!bb.Contains(a))bb.Add(a);
        }
        for(int y=0;y<n;y++)
        {
            token.ThrowIfCancellationRequested();for(int x=0;x<n;x++)
            {
                int p=y*n+x,k=keys[p],a=y*stride+x;
                if(y==0||keys[p-n]!=k)Add(k,a,a+1);
                if(x==n-1||keys[p+1]!=k)Add(k,a+1,a+stride+1);
                if(y==n-1||keys[p+n]!=k)Add(k,a+stride+1,a+stride);
                if(x==0||keys[p-1]!=k)Add(k,a+stride,a);
            }
        }
        var points=adjacency.Keys.ToDictionary(p=>p,p=>new Vec(p%stride,p/stride));
        bool Border(int p)=>p%stride==0||p%stride==n||p/stride==0||p/stride==n;
        bool Corner(int p)=>(p%stride==0||p%stride==n)&&(p/stride==0||p/stride==n);
        for(int pass=0;pass<options.SmoothIterations;pass++)
        {
            token.ThrowIfCancellationRequested();var next=new Dictionary<int,Vec>(points.Count);
            foreach(var (p,ns) in adjacency)
            {
                var v=points[p];if(ns.Count==2&&!Border(p)){var a=points[ns[0]];var b=points[ns[1]];v=new(v.X*.5+(a.X+b.X)*.25,v.Y*.5+(a.Y+b.Y)*.25);}next[p]=v;
            }
            points=next;
        }
        var chains=new List<Chain>();var visited=new HashSet<long>();var edgeMap=new Dictionary<long,EdgeInfo>();
        bool Anchor(int p)=>adjacency[p].Count!=2||Corner(p);
        void Build(int start,int neighbour)
        {
            token.ThrowIfCancellationRequested();var nodes=new List<int>{start};int previous=start,current=neighbour;
            for(int steps=0;steps<=adjacency.Count+1;steps++)
            {
                visited.Add(EdgeKey(previous,current));nodes.Add(current);
                if(current==start||Anchor(current))break;
                int next=adjacency[current][0]==previous?adjacency[current][1]:adjacency[current][0];previous=current;current=next;
            }
            int id=chains.Count;for(int i=0;i<nodes.Count-1;i++)edgeMap[EdgeKey(nodes[i],nodes[i+1])]=new(id,nodes[i]);
            var raw=nodes.Select(p=>points[p]).ToList();double epsilon=Math.Max(0,options.ContourTolerance)*n/1000;
            List<Vec> simplified;
            if(nodes[0]==nodes[^1]&&nodes.Count>5)
            {
                int half=nodes.Count/2;simplified=Simplify(raw.Take(half+1).ToList(),epsilon);simplified.AddRange(Simplify(raw.Skip(half).ToList(),epsilon).Skip(1));
                if(simplified.Count<4)simplified=raw;
            }
            else simplified=Simplify(raw,epsilon);
            chains.Add(new(){Vertices=nodes.ToArray(),Points=simplified});
        }
        foreach(int start in adjacency.Keys.Order())if(Anchor(start))foreach(int next in adjacency[start].Order())if(!visited.Contains(EdgeKey(start,next)))Build(start,next);
        foreach(int start in adjacency.Keys.Order())foreach(int next in adjacency[start].Order())if(!visited.Contains(EdgeKey(start,next)))Build(start,next);

        var regions=new List<NativeRegion>();var regionIds=new byte[n*n];double scale=1000.0/n;
        foreach(var (key,pixels) in groupPixels)
        {
            token.ThrowIfCancellationRequested();var refs=new HashSet<(int,bool)>();
            foreach(var (a,b) in regionEdges[key]){var e=edgeMap[EdgeKey(a,b)];refs.Add((e.Chain,e.Origin==a));}
            var outgoing=new SortedDictionary<int,List<Directed>>();
            foreach(var (id,forward) in refs.OrderBy(v=>v.Item1).ThenBy(v=>v.Item2))
            {
                var v=chains[id].Vertices;int start=forward?v[0]:v[^1],end=forward?v[^1]:v[0];
                int sd=forward?Direction(v[0],v[1],stride):Direction(v[^1],v[^2],stride),ed=forward?Direction(v[^2],v[^1],stride):Direction(v[1],v[0],stride);
                if(!outgoing.TryGetValue(start,out var list))outgoing[start]=list=[];list.Add(new(id,forward,start,end,sd,ed));
            }
            var path=new StringBuilder();
            foreach(int start in outgoing.Keys.ToArray())while(outgoing[start].Count>0)
            {
                int current=start,previousDirection=outgoing[start][0].StartDirection;bool first=true;int guard=0;
                do
                {
                    if(++guard>refs.Count+2||!outgoing.TryGetValue(current,out var choices)||choices.Count==0)throw new InvalidOperationException("Не удалось замкнуть общий контур. Уменьшите сглаживание.");
                    int pick=Enumerable.Range(0,choices.Count).MinBy(i=>Priority(choices[i].StartDirection,previousDirection));var edge=choices[pick];choices.RemoveAt(pick);
                    var pts=chains[edge.Chain].Points;IEnumerable<Vec> ordered=edge.Forward?pts:pts.AsEnumerable().Reverse();
                    int index=0;foreach(var point in ordered)
                    {
                        if(first){path.Append('M').Append(F(point.X*scale)).Append(' ').Append(F(point.Y*scale));first=false;}
                        else if(index>0)path.Append('L').Append(F(point.X*scale)).Append(' ').Append(F(point.Y*scale));index++;
                    }
                    current=edge.End;previousDirection=edge.EndDirection;
                }while(current!=start);
                path.Append('Z');
            }
            bool manual=key>=100000;int colour=draft.Labels[pixels[0]];double angle=manual?draft.Overrides[key-100000].Angle:(key/3%bins)*180.0/bins;
            double width=manual?draft.Overrides[key-100000].Width:widthTargets[colour,key%3];
            var r=new NativeRegion{Id=manual?"patch_"+draft.Overrides[key-100000].Id:$"{draft.Palette[colour].Id}_a{key/3%bins:00}_w{key%3}",D=path.ToString(),Colour=colour,Angle=Math.Round(angle,2),Width=Math.Round(width,2)};
            r.Geometry=Geometry.Parse(r.D);r.Geometry.Freeze();r.PreviewAnchor=new((pixels.MaxBy(p=>depth[p])%n+.5)*scale,(pixels.MaxBy(p=>depth[p])/n+.5)*scale);
            foreach(int p in pixels)regionIds[p]=(byte)regions.Count;
            regions.Add(r);
        }
        // Labels are checked against the actual simplified, ordered vector geometry.
        for(int colour=0;colour<draft.Palette.Count;colour++)
        {
            var candidates=patches.Where(p=>p.Colour==colour).OrderByDescending(p=>p.Depth).Select(p=>p.Anchor).ToList();bool found=false;
            foreach(int pixel in candidates)
            {
                var point=new Point((pixel%n+.5)*scale,(pixel/n+.5)*scale);int owner=-1;
                for(int i=0;i<regions.Count;i++)if(regions[i].Geometry!.Bounds.Contains(point)&&regions[i].Geometry!.FillContains(point))owner=i;
                if(owner>=0&&regions[owner].Colour==colour){regions[owner].Label=[point.X,point.Y];found=true;break;}
            }
            if(!found)draft.Warnings.Add($"У цвета {draft.Palette[colour].Id} нет видимой метки. Уменьшите упрощение контуров или объедините цвет.");
        }
        if(draft.Warnings.Count>0&&(options.SmoothIterations>0||options.ContourTolerance>0))
        {
            var safe=options.Copy();safe.SmoothIterations/=2;safe.ContourTolerance=safe.SmoothIterations==0?0:options.ContourTolerance/2;
            Rebuild(draft,safe,token);draft.Warnings.Add("Сглаживание автоматически уменьшено, чтобы сохранить метки мелких оттенков.");return;
        }
        var sums=new (double L,double A,double B,int Count)[draft.Palette.Count];
        for(int p=0;p<draft.Labels.Length;p++){int c=draft.Labels[p];var v=draft.SourceLabs[p];sums[c].L+=v.L;sums[c].A+=v.A;sums[c].B+=v.B;sums[c].Count++;}
        for(int c=0;c<draft.Palette.Count;c++){var v=sums[c];draft.Palette[c].PixelCount=v.Count;if(v.Count>0)draft.Palette[c].SourceLab=new(v.L/v.Count,v.A/v.Count,v.B/v.Count);}
        draft.Regions=regions;draft.RegionIds=regionIds;
        draft.ColourOutlines=PreviewGeometry.Outlines(draft);
    }
    static int[] DepthMap(int[] keys,int n,CancellationToken token)
    {
        var depth=new int[keys.Length];
        for(int y=0;y<n;y++)
        {
            token.ThrowIfCancellationRequested();for(int x=0;x<n;x++)
            {
                int p=y*n+x;bool edge=x==0||y==0||x==n-1||y==n-1||(x>0&&keys[p-1]!=keys[p])||(x<n-1&&keys[p+1]!=keys[p])||(y>0&&keys[p-n]!=keys[p])||(y<n-1&&keys[p+n]!=keys[p]);
                depth[p]=edge?0:100000;if(x>0)depth[p]=Math.Min(depth[p],depth[p-1]+1);if(y>0)depth[p]=Math.Min(depth[p],depth[p-n]+1);
            }
        }
        for(int p=keys.Length-1;p>=0;p--){if(p%n<n-1)depth[p]=Math.Min(depth[p],depth[p+1]+1);if(p/n<n-1)depth[p]=Math.Min(depth[p],depth[p+n]+1);}return depth;
    }
    static List<Vec> Simplify(List<Vec> points,double epsilon)
    {
        if(points.Count<3||epsilon<=0)return points;
        var keep=new bool[points.Count];keep[0]=keep[^1]=true;var stack=new Stack<(int,int)>();stack.Push((0,points.Count-1));
        while(stack.Count>0)
        {
            var (start,end)=stack.Pop();var a=points[start];var b=points[end];double dx=b.X-a.X,dy=b.Y-a.Y,den=dx*dx+dy*dy,best=epsilon*epsilon;int at=-1;
            for(int i=start+1;i<end;i++){var p=points[i];double t=den>0?Math.Clamp(((p.X-a.X)*dx+(p.Y-a.Y)*dy)/den,0,1):0;double d=Math.Pow(p.X-a.X-t*dx,2)+Math.Pow(p.Y-a.Y-t*dy,2);if(d>best){best=d;at=i;}}
            if(at>=0){keep[at]=true;stack.Push((start,at));stack.Push((at,end));}
        }
        return points.Where((_,i)=>keep[i]).ToList();
    }
}
